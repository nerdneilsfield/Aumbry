English | [简体中文](../zh-CN/directories-and-access.md)

# Directories and access control

Aumbry organizes access around a directory tree instead of a public homepage or per-item passwords. The root URL (`/`) shows a static entry page with a link to **管理员入口** (`/admin`), so visitors can browse only the directory (`/d/<dir-id>`) or item (`/r/<id>`, `/p/<id>`) links you share with them.

## Visibility rules at a glance

- **Unmounted items (drafts):** An item mounted in zero directories returns HTTP `403 forbidden` to every visitor on metadata, XML content, and item assets. Admins still see unmounted items under **未挂载条目** in `/admin`.
- **Single-directory inheritance:** Setting a password on a directory protects that directory and all of its descendants automatically.
- **No per-item passwords:** Passwords exist only on directories; Aumbry has no standalone per-report password feature.
- **No scheduled unlocks:** Directory unlock state persists in the visitor's encrypted, signed `aumbry_unlocked` cookie (`30 days` TTL) until the cookie expires or the directory password changes. There is no timed or scheduled unlock window.

## Create directories and manage passwords

### Via the Admin console (`/admin`)

1. Open `/admin` in your browser and sign in with `admin.user` and your admin password.
2. To create a top-level directory, select **新建根目录**, enter a **名称** (and optional **描述**), leave **访问密码** empty for a public directory or enter a password to protect the subtree, then select **保存**.
3. To create a child directory, select the parent directory in the left tree, select **子目录**, complete the form, and select **保存**.
4. To set, replace, or remove a password on an existing directory:

   > **Caution — Session invalidation:** Setting, changing, or clearing a directory password immediately invalidates every visitor `aumbry_unlocked` cookie previously issued for that directory. Visitors must unlock again with the new password, or reload freely if the password was cleared.

   1. Select the target directory in the left tree.
   2. Select **密码** in the toolbar.
   3. To set or rotate the password, enter **新密码** and select **保存**. To remove protection, select **清除密码** (shown when `has_password` is true).

   Expected result: The directory lock badge updates in the admin tree and unlocked subtrees become immediately accessible or locked according to the new password state.

### Via the Admin HTTP API

Authenticate first (`POST /api/v1/admin/login`), then manage directory passwords programmatically (requests below use cookie jar `admin.jar`):

1. Create a directory with an initial password (`parent_id` optional; omit or set `null` for root):

   ```sh
   curl -s -b admin.jar -H "Content-Type: application/json" \
     -d '{"name":"Team Private","description":"Internal team notes","password":"team-secret"}' \
     http://127.0.0.1:8080/api/v1/admin/dirs
   ```

   Expected response (HTTP `201`):

   ```json
   {"id":"4ho9VKNPRj2h"}
   ```

2. Set or change the password on an existing directory (`PATCH /api/v1/admin/dirs/{id}`):

   ```sh
   curl -i -b admin.jar -X PATCH -H "Content-Type: application/json" \
     -d '{"password":"new-password"}' \
     http://127.0.0.1:8080/api/v1/admin/dirs/4ho9VKNPRj2h
   ```

   Expected response: HTTP `204 No Content`.

3. Clear the password by passing an empty string `""`:

   ```sh
   curl -i -b admin.jar -X PATCH -H "Content-Type: application/json" \
     -d '{"password":""}' \
     http://127.0.0.1:8080/api/v1/admin/dirs/4ho9VKNPRj2h
   ```

   Expected response: HTTP `204 No Content`.

## Inheritance and `protected` vs `has_password`

Access checks walk upward from the requested directory to the tree root:

1. A directory is accessible to a visitor only if no ancestor (including itself) has a password, **or** the visitor holds a valid `aumbry_unlocked` cookie matching the current password of any ancestor (including itself).
2. Opening `GET /api/v1/dirs/{id}` or unlocking via `POST /api/v1/dirs/{id}/unlock` checks the **nearest protected ancestor (or the directory itself)**. Unlocking an ancestor unlocks its entire subtree. When a child directory defines its own password while the parent remains locked (or unlocked separately), calling `/unlock` on the child verifies that child's own password and unlocks only the child subtree without unlocking the parent.
3. When viewing a public parent directory that contains a locked child directory:
   - The child appears in `children` with `"locked": true` and an empty `"description": ""`.
   - Directory search (`GET /api/v1/dirs/{id}/search`) searches only the unlocked portion of the subtree, hiding items inside locked child directories until unlocked.
4. Visitor unlock example against a child directory `Weekly Briefs` (`50h0cpGGYRkM`) under password-protected `Team Private` (`4ho9VKNPRj2h`):

   ```sh
   curl -s http://127.0.0.1:8080/api/v1/dirs/50h0cpGGYRkM
   ```

   Expected response (HTTP `401`):

   ```json
   {"dir_name":"Weekly Briefs","error":"locked","locked":true,"message":"this directory is password protected"}
   ```

   Unlock with the ancestor password:

   ```sh
   curl -s -c vis.jar -H "Content-Type: application/json" \
     -d '{"password":"team-secret"}' \
     http://127.0.0.1:8080/api/v1/dirs/50h0cpGGYRkM/unlock
   ```

   Expected response (HTTP `200`, sets `aumbry_unlocked` cookie; limited to `10 requests/min` per IP):

   ```json
   {"ok":true}
   ```

### Difference between `protected` and `has_password`

`aumbry dirs` returns both boolean fields on every directory. Do not rely on `has_password` alone to decide whether a directory is public:

| Field | Scope | Value for a child under a locked parent (no password of its own) | When to inspect |
| :--- | :--- | :--- | :--- |
| `has_password` | Direct setting on this node only | `false` | Admin UI showing whether **清除密码** applies to this node |
| `protected` | Effective access status across node + ancestors | `true` | Checking whether visitors need a password to open the directory |

Example output from `aumbry dirs --format tree`:

```text
- Public Reports (id=DRTxD0OSpDPZ, items=0, public)
- Team Private (id=4ho9VKNPRj2h, items=0, password)
  - Weekly Briefs (id=50h0cpGGYRkM, items=0, protected)
```

## Multi-directory mounting and item visibility

An item can be mounted in multiple directories at the same time (via `aumbry push --dir A --dir B` or **保存挂载** in the `/admin` item details dialog).

> **Caution — Mounting to any public directory exposes the item:** Visitor access follows **any-visible (OR)** semantics: a visitor can read an item and its assets if **at least one** of its mounted directories is accessible. Mounting a protected item into an additional public directory makes the item readable to anyone who holds the item link.

Behavior when viewing a multi-mounted item:

- **Visible mounts only:** `GET /api/v1/items/{id}` lists only the subset of mounted directories the current visitor is allowed to open (`dirs`). Locked directories stay omitted so visitors cannot discover private directory names or IDs.
- **Related items filtering:** Each `<related-ids>/<id>` entry returned in `related` is filtered by the visitor's read access; items mounted exclusively in locked directories or unmounted drafts are omitted.
- **Assets follow items:** `GET /api/v1/assets/{hash}` allows access whenever any item referencing that asset hash is readable by the caller.
- **Unmounted items (drafts) return `403`:** Deleting a directory removes mounts on that directory (cascading to child directories) without deleting items; any item left with zero mounts immediately returns HTTP `403 forbidden` to visitors:

  ```json
  {"error":"forbidden","message":"this item is not accessible"}
  ```

## Share links (no password)

A share link lets someone open one directory without a password and without seeing anything above it or beside it.

1. Give the parent directory (or the top-level directory) a password. A public parent can be read by anyone who has its link, and the shared directory's breadcrumb leads to it.
2. In `/admin`, select the directory to share, click **No-password share / feeds** (免密分享 / 订阅), enter a label such as the friend's name, and click **Generate token** (生成 Token).
3. Click **Copy share link (no password)** (复制分享链接（免密码）) and send the link. It has the form `/d/<dir_id>?token=ad_...`. The token is shown only once.

When the friend opens the link, the page exchanges the token for the visitor cookie (`POST /api/v1/dirs/{id}/unlock` with `{"token":"ad_..."}`) and removes the token from the address bar. The friend can then read the directory, its subdirectories that have no password of their own, and their items and images. The breadcrumb starts at the shared directory; the parent and sibling directories stay locked, and an item mounted elsewhere lists only the directories the friend can open.

The share link uses the same directory read token as the feeds below, with the same scope. Revoking or rotating the token in `/admin` ends access on the friend's next request; changing directory passwords does not.

## Directory feeds, read tokens, and revision isolation

- **RSS & Podcast feeds:** Every directory exposes `GET /feeds/{dir_id}/rss.xml` and `GET /feeds/{dir_id}/podcast.xml` (up to 50 visible items). Public directories allow anonymous access with enclosures pointing directly to `/api/v1/assets/{hash}`. Protected directories ignore browser admin/visitor cookies and require a directory-scoped read token (`?token=ad_...`) issued in `/admin`, respond with `Cache-Control: private, no-store`, and proxy audio enclosures via `/feeds/{dir_id}/assets/{hash}?token=...`.
- **Child-lock boundary & password decoupling:** An `ad_` token issued for directory `D` grants read/feed access to `D` and its unprotected descendants, never penetrating a descendant `C` with its own independent password (issue a dedicated token for `C`). Changing a directory's visitor password does not revoke issued `ad_` tokens; rotate or revoke tokens explicitly in `/admin`.
- **Dual-gate revision history privacy:** Reading historical snapshots (`GET /api/v1/items/{id}/revisions` and `?rev=N`) and revision-exclusive assets enforces both gates for non-admins: the item must currently be readable, and the requested revision's `item_revision_mounts` must still include at least one directory currently accessible to the caller (prior private revisions never leak if an item is later republished to a public directory, and clearing a directory's password later does not retroactively expose historical snapshots recorded while it was protected).
- **Filtered backlinks:** `referenced_by` on `GET /api/v1/items/{id}` omits unmounted drafts and any citing report stored only in directories locked to the current caller.

## MCP endpoint (`/mcp`) authorization matrix

The `/mcp` endpoint serves agents and automation clients exclusively: it **ignores all browser admin and visitor cookies** and recomputes authorization against SQLite on every request and every tool call (revoking an `ad_` token invalidates active MCP sessions on the very next call):

| Caller credentials | Readable scope | `push_item` |
| :--- | :--- | :--- |
| **Unauthenticated (anonymous)** | Public directories and published items (plus B1-eligible public historical revisions), reached by a known ID only: `list_dirs` requires `parent_id`, and `list_items` / `search_items` require `dir_id` (otherwise tool error `forbidden`), so public directories cannot be enumerated; `list_dirs` marks locked child dirs `locked: true` with empty `description` | Denied (tool error `unauthorized`) |
| **`Bearer ad_<...>`** | Only the A1-authorized subtree (`accessibleByDirToken`, stopping at any descendant with its own password) and its published items/visible revisions | Denied (tool error `forbidden`) |
| **`Bearer <api_token>`** (+ optional `X-Aumbry-Dir-Tokens: ad_...,ad_...`) | Public directories + `X-Aumbry-Dir-Tokens` subtrees + **caller-owned items/revisions (`created_by == digest`)** including own drafts and own protected items; explicit `dir_id` intersects visibility strictly; **cannot read other tokens' drafts or ungranted protected items** | **Allowed** (rejects XML referencing local relative binary assets) |
