package api

import (
	"net/http"
	"testing"
)

// Share links (v2.1 §2): a directory token redeemed through unlock opens that subtree only.
func TestShareLinkOpensOnlyTheSharedSubtree(t *testing.T) {
	e := newEnv(t)
	admin := e.admin()
	p := admin.createDir("", "Private", "pw-parent")
	c := admin.createDir(p, "Shared", "")
	c1 := admin.createDir(c, "Shared Child", "")
	c2 := admin.createDir(c, "Locked Child", "pw-c2")
	sib := admin.createDir(p, "Sibling", "")
	inC := admin.ingestOK(ingestReq{xml: xmlDoc(docOpts{title: "In C"}), dirs: []string{c}})
	inBoth := admin.ingestOK(ingestReq{xml: xmlDoc(docOpts{title: "In C and Sibling"}), dirs: []string{c, sib}})
	inSib := admin.ingestOK(ingestReq{xml: xmlDoc(docOpts{title: "In Sibling"}), dirs: []string{sib}})

	newToken := func(dir string) (id, token string) {
		resp := admin.do("POST", "/api/v1/admin/dirs/"+dir+"/tokens", map[string]string{"label": "friend"})
		if resp.status != http.StatusCreated {
			t.Fatalf("create token: %d %s", resp.status, resp.body)
		}
		return resp.json()["id"].(string), resp.json()["token"].(string)
	}
	tokCID, tokC := newToken(c)
	_, tokSib := newToken(sib)

	friend := e.anon()
	if st := friend.do("GET", "/api/v1/dirs/"+c, nil).status; st != http.StatusUnauthorized {
		t.Fatalf("C before redeeming = %d, want 401", st)
	}

	// Wrong-directory token, both credentials, and no credential are refused.
	if resp := friend.do("POST", "/api/v1/dirs/"+c+"/unlock", map[string]string{"token": tokSib}); resp.status != http.StatusUnauthorized {
		t.Fatalf("sibling token on C = %d %s, want 401", resp.status, resp.body)
	}
	if st := friend.do("POST", "/api/v1/dirs/"+c+"/unlock", map[string]string{"token": tokC, "password": "pw-parent"}).status; st != http.StatusBadRequest {
		t.Fatalf("token and password together = %d, want 400", st)
	}
	if st := friend.do("POST", "/api/v1/dirs/"+c+"/unlock", map[string]string{}).status; st != http.StatusBadRequest {
		t.Fatalf("no credential = %d, want 400", st)
	}

	if resp := friend.do("POST", "/api/v1/dirs/"+c+"/unlock", map[string]string{"token": tokC}); resp.status != http.StatusOK {
		t.Fatalf("redeem C token = %d %s", resp.status, resp.body)
	}
	dir := friend.do("GET", "/api/v1/dirs/"+c, nil)
	if dir.status != http.StatusOK {
		t.Fatalf("C after redeeming = %d %s", dir.status, dir.body)
	}
	view := dir.json()
	if view["parent_id"] != nil {
		t.Errorf("C parent_id = %v, want null", view["parent_id"])
	}
	if crumbs := view["breadcrumb"].([]any); len(crumbs) != 1 || crumbs[0].(map[string]any)["id"] != c {
		t.Errorf("C breadcrumb = %v, want only C", crumbs)
	}
	for path, want := range map[string]int{
		"/api/v1/dirs/" + c1:                http.StatusOK,
		"/api/v1/items/" + inC:              http.StatusOK,
		"/api/v1/items/" + inC + "/content": http.StatusOK,
		"/api/v1/dirs/" + p:                 http.StatusUnauthorized,
		"/api/v1/dirs/" + sib:               http.StatusUnauthorized,
		"/api/v1/dirs/" + c2:                http.StatusUnauthorized,
		"/api/v1/items/" + inSib:            http.StatusForbidden,
	} {
		if st := friend.do("GET", path, nil).status; st != want {
			t.Errorf("GET %s = %d, want %d", path, st, want)
		}
	}
	// An item also mounted in the sibling only lists the shared directory.
	if dirs := friend.do("GET", "/api/v1/items/"+inBoth, nil).json()["dirs"].([]any); len(dirs) != 1 || dirs[0].(map[string]any)["id"] != c {
		t.Errorf("item dirs = %v, want only C", dirs)
	}

	// A password unlock afterwards keeps the share entry, and both work.
	if st := friend.do("POST", "/api/v1/dirs/"+c2+"/unlock", map[string]string{"password": "pw-c2"}).status; st != http.StatusOK {
		t.Fatalf("unlock C2 = %d", st)
	}
	for _, d := range []string{c, c2} {
		if st := friend.do("GET", "/api/v1/dirs/"+d, nil).status; st != http.StatusOK {
			t.Errorf("after password unlock GET dir %s = %d, want 200", d, st)
		}
	}

	// Rotating the token ends the share at once; the password entry stays.
	if st := admin.do("POST", "/api/v1/admin/dirs/"+c+"/tokens/"+tokCID+"/rotate", nil).status; st != http.StatusOK {
		t.Fatalf("rotate = %d", st)
	}
	if st := friend.do("GET", "/api/v1/dirs/"+c, nil).status; st != http.StatusUnauthorized {
		t.Errorf("C after rotation = %d, want 401", st)
	}
	if st := friend.do("GET", "/api/v1/dirs/"+c2, nil).status; st != http.StatusOK {
		t.Errorf("C2 after rotating the C token = %d, want 200", st)
	}

	// Revoking works the same way.
	tokC2ID, tokC2 := newToken(c)
	other := e.anon()
	if st := other.do("POST", "/api/v1/dirs/"+c+"/unlock", map[string]string{"token": tokC2}).status; st != http.StatusOK {
		t.Fatalf("redeem second token = %d", st)
	}
	if st := admin.do("DELETE", "/api/v1/admin/dirs/"+c+"/tokens/"+tokC2ID, nil).status; st != http.StatusNoContent {
		t.Fatalf("revoke = %d", st)
	}
	if st := other.do("GET", "/api/v1/dirs/"+c, nil).status; st != http.StatusUnauthorized {
		t.Errorf("C after revocation = %d, want 401", st)
	}
}
