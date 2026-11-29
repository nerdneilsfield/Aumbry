package api

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/nerdneilsfield/aumbry/internal/auth"
)

type crumb struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type childDir struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Locked      bool   `json:"locked"`
}

type dirView struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Protected   bool          `json:"protected"`
	ParentID    *string       `json:"parent_id"`
	Breadcrumb  []crumb       `json:"breadcrumb"`
	Children    []childDir    `json:"children"`
	Items       []itemSummary `json:"items"`
}

// requireDir loads the tree and the directory, answering 404 or 401 itself when the caller cannot open it.
func (s *Server) requireDir(w http.ResponseWriter, r *http.Request) (*dirTree, viewer, *dirRec, bool) {
	t, err := s.loadTree(r.Context())
	if err != nil {
		internalError(w, r, err)
		return nil, viewer{}, nil, false
	}
	d := t.dirs[chi.URLParam(r, "id")]
	if d == nil {
		writeError(w, http.StatusNotFound, "not_found", "directory not found")
		return nil, viewer{}, nil, false
	}
	v := s.viewerFor(r, s.db, t)
	if !t.accessible(v, d.ID) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error": "locked", "message": "this directory is password protected",
			"locked": true, "dir_name": d.Name,
		})
		return nil, viewer{}, nil, false
	}
	return t, v, d, true
}

func (s *Server) getDir(w http.ResponseWriter, r *http.Request) {
	t, v, d, ok := s.requireDir(w, r)
	if !ok {
		return
	}
	view := dirView{
		ID: d.ID, Name: d.Name, Description: d.Description, Protected: !t.isPublic(d.ID),
		Breadcrumb: []crumb{}, Children: []childDir{}, Items: []itemSummary{},
	}
	// Walk up while the ancestors are still visible; a hidden ancestor ends the trail.
	t.ancestors(d.ID, func(cur *dirRec) bool {
		if !t.accessible(v, cur.ID) {
			return false
		}
		view.Breadcrumb = append([]crumb{{ID: cur.ID, Name: cur.Name}}, view.Breadcrumb...)
		return true
	})
	if d.ParentID != "" && t.accessible(v, d.ParentID) {
		parent := d.ParentID
		view.ParentID = &parent
	}
	for _, id := range t.kids[d.ID] {
		kid := t.dirs[id]
		child := childDir{ID: kid.ID, Name: kid.Name, Description: kid.Description, Locked: !t.accessible(v, kid.ID)}
		if child.Locked {
			child.Description = ""
		}
		view.Children = append(view.Children, child)
	}
	var rows []itemRow
	err := s.db.SelectContext(r.Context(), &rows, `SELECT `+itemColumns+` FROM items i
		JOIN directory_items di ON di.item_id = i.id WHERE di.directory_id = ?
		ORDER BY i.report_date DESC, i.created_at DESC, i.id`, d.ID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	view.Items = summaries(rows)
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) unlockDir(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
		Token    string `json:"token"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if (body.Password == "") == (body.Token == "") {
		writeError(w, http.StatusBadRequest, "invalid_request", "give exactly one of password or token")
		return
	}
	t, err := s.loadTree(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	id := chi.URLParam(r, "id")
	if t.dirs[id] == nil {
		writeError(w, http.StatusNotFound, "not_found", "directory not found")
		return
	}
	// Keep the visitor's still-valid password entries and all share entries (re-checked on each request).
	unlocked := map[string]string{}
	for dir := range s.viewerFor(r, s.db, t).unlocked {
		unlocked[dir] = auth.Fingerprint(t.dirs[dir].PasswordHash)
	}
	for key, fp := range s.auth.Unlocked(r) {
		if strings.HasPrefix(key, shareCookiePrefix) {
			unlocked[key] = fp
		}
	}
	if body.Token != "" {
		var tok struct {
			ID        string `db:"id"`
			TokenHash string `db:"token_hash"`
		}
		err := sql.ErrNoRows
		if strings.HasPrefix(strings.TrimSpace(body.Token), dirTokenPrefix) {
			err = s.db.GetContext(r.Context(), &tok, `SELECT id, token_hash FROM directory_tokens
				WHERE directory_id = ? AND token_hash = ?`, id, auth.TokenDigest(body.Token))
		}
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "invalid_token", "this share link is invalid or has been revoked")
			return
		}
		if err != nil {
			internalError(w, r, err)
			return
		}
		unlocked[shareCookiePrefix+tok.ID] = auth.Fingerprint(tok.TokenHash)
	} else {
		// The password that guards this directory belongs to its nearest protected ancestor (or itself).
		guard := t.protectedAncestor(id)
		if guard == nil {
			writeError(w, http.StatusBadRequest, "no_password", "this directory is not password protected")
			return
		}
		if bcrypt.CompareHashAndPassword([]byte(guard.PasswordHash), []byte(body.Password)) != nil {
			writeError(w, http.StatusUnauthorized, "invalid_password", "incorrect password")
			return
		}
		unlocked[guard.ID] = auth.Fingerprint(guard.PasswordHash)
	}
	if err := s.auth.SetUnlocked(w, r, unlocked); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
