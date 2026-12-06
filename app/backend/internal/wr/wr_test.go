package wr

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Integration tests: need DATABASE_URL (any empty-able Postgres). Each test run uses its own schema.

type env_ struct {
	t       *testing.T
	s       *Server
	cookie  string
	token   string // read+write, all projects
	roToken string
}

func setup(t *testing.T) *env_ {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "t_" + strings.ToLower(randToken(6))
	schema = strings.NewReplacer("-", "x", "_", "x").Replace(schema)
	if _, err := admin.Exec(ctx, "create schema "+schema); err != nil {
		t.Fatal(err)
	}
	sep := "?"
	if strings.Contains(url, "?") {
		sep = "&"
	}
	pool, err := pgxpool.New(ctx, url+sep+"search_path="+schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close(); admin.Exec(ctx, "drop schema "+schema+" cascade"); admin.Close() })
	if err := Migrate(ctx, pool, "../../../db/migrations"); err != nil {
		t.Fatal(err)
	}
	cfg := Config{AppURL: "http://localhost:8080", SessionHours: 1, ReadLimit: 1000, WriteLimit: 1000, StaticDir: "/nonexistent"}
	e := &env_{t: t, s: New(cfg, pool), token: "wr_rw", roToken: "wr_ro"}
	var uid string
	if err := pool.QueryRow(ctx, `insert into users(sentra_id,email,name) values('u1','rev@example.com','Rev') returning id`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	pool.Exec(ctx, `insert into sessions(id,user_id,expires_at) values($1,$2,now()+interval '1 hour')`, sha256hex("sess"), uid)
	e.cookie = "sess"
	pool.Exec(ctx, `insert into api_tokens(name,hash,can_write) values('agent',$1,true),('reader',$2,false)`, sha256hex(e.token), sha256hex(e.roToken))
	pool.Exec(ctx, `insert into api_tokens(name,hash,can_write,project_slug) values('scoped',$1,true,'only-this')`, sha256hex("wr_scoped"))
	pool.Exec(ctx, `insert into api_tokens(name,hash,can_write,revoked_at) values('dead',$1,true,now())`, sha256hex("wr_dead"))
	return e
}

func (e *env_) do(method, path, token string, cookie bool, body any, hdr ...string) (int, map[string]any) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	}
	r := httptest.NewRequest(method, path, rd)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if cookie {
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: e.cookie})
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	e.s.ServeHTTP(w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func num(m map[string]any, k string) int {
	f, _ := m[k].(float64)
	return int(f)
}

func TestApprovalBindsToRevision(t *testing.T) {
	e := setup(t)
	doc := map[string]any{"task_id": "T-1", "project": "Demo", "content": "# v1"}

	code, d := e.do("POST", "/api/v1/documents", e.token, false, doc)
	if code != 201 || num(d, "current_revision") != 1 || d["project"] != "demo" || d["status"] != "submitted" {
		t.Fatalf("create: %d %v", code, d)
	}
	id := d["id"].(string)

	// Approve revision 1 as a human.
	code, d = e.do("POST", "/api/ui/documents/"+id+"/decision", "", true, map[string]any{"decision": "approve", "revision": 1})
	if code != 200 || d["status"] != "approved" || d["approved_is_current"] != true {
		t.Fatalf("approve: %d %v", code, d)
	}

	// Agent submits revision 2: approval is superseded, status returns to submitted.
	doc["content"], doc["base_revision"] = "# v2", 1
	code, d = e.do("POST", "/api/v1/documents", e.token, false, doc)
	if code != 200 || num(d, "current_revision") != 2 || d["status"] != "submitted" || d["approved_is_current"] != false {
		t.Fatalf("revise: %d %v", code, d)
	}
	code, d = e.do("GET", "/api/v1/projects/demo/documents/T-1", e.token, false, nil)
	if code != 200 || num(d, "approved_revision") != 1 || num(d, "current_revision") != 2 {
		t.Fatalf("read: %d %v", code, d)
	}
	_, d = e.do("GET", "/api/ui/documents/"+id, "", true, nil)
	revs := d["revisions"].([]any)
	if revs[0].(map[string]any)["superseded"] != true || revs[1].(map[string]any)["superseded"] != false {
		t.Fatalf("superseded flags: %v", revs)
	}

	// A decision on the old revision is refused.
	code, _ = e.do("POST", "/api/ui/documents/"+id+"/decision", "", true, map[string]any{"decision": "approve", "revision": 1})
	if code != 409 {
		t.Fatalf("stale decision: %d", code)
	}
}

func TestAgentTokenCannotReview(t *testing.T) {
	e := setup(t)
	_, d := e.do("POST", "/api/v1/documents", e.token, false, map[string]any{"task_id": "T-1", "project": "demo", "content": "x"})
	id := d["id"].(string)
	if code, _ := e.do("POST", "/api/ui/documents/"+id+"/decision", e.token, false, map[string]any{"decision": "approve", "revision": 1}); code != 403 {
		t.Fatalf("token approve: %d", code)
	}
	if code, _ := e.do("POST", "/api/ui/documents/"+id+"/decision", "", false, map[string]any{"decision": "approve", "revision": 1}); code != 401 {
		t.Fatalf("anonymous approve: %d", code)
	}
	if code, _ := e.do("POST", "/api/ui/documents/"+id+"/decision", "", true, map[string]any{"decision": "approve", "revision": 1}, "Origin", "https://evil.example"); code != 403 {
		t.Fatalf("cross-origin approve: %d", code)
	}
}

func TestStaleBaseRevision(t *testing.T) {
	e := setup(t)
	doc := map[string]any{"task_id": "T-1", "project": "demo", "content": "a"}
	e.do("POST", "/api/v1/documents", e.token, false, doc)
	doc["content"] = "b" // update without base_revision
	if code, d := e.do("POST", "/api/v1/documents", e.token, false, doc); code != 409 || num(d, "current_revision") != 1 {
		t.Fatalf("missing base: %d %v", code, d)
	}
	doc["base_revision"] = 5
	if code, _ := e.do("POST", "/api/v1/documents", e.token, false, doc); code != 409 {
		t.Fatalf("stale base: %d", code)
	}
	doc["base_revision"] = 1
	if code, d := e.do("POST", "/api/v1/documents", e.token, false, doc); code != 200 || num(d, "current_revision") != 2 {
		t.Fatalf("good base: %d %v", code, d)
	}
	// Same content again is a no-op, not a new revision.
	doc["base_revision"] = 2
	if code, d := e.do("POST", "/api/v1/documents", e.token, false, doc); code != 200 || num(d, "current_revision") != 2 || d["revision_created"] != false {
		t.Fatalf("noop: %d %v", code, d)
	}
}

func TestRfcNumbers(t *testing.T) {
	e := setup(t)
	_, a := e.do("POST", "/api/v1/documents", e.token, false, map[string]any{"task_id": "plan-a", "project": "demo", "content": "A", "kind": "rfc"})
	_, b := e.do("POST", "/api/v1/documents", e.token, false, map[string]any{"task_id": "plan-b", "project": "demo", "content": "B", "kind": "rfc"})
	_, o := e.do("POST", "/api/v1/documents", e.token, false, map[string]any{"task_id": "plan-c", "project": "other", "content": "C", "kind": "rfc"})
	if num(a, "rfc_no") != 1 || num(b, "rfc_no") != 2 || num(o, "rfc_no") != 1 {
		t.Fatalf("rfc_no: %v %v %v", a["rfc_no"], b["rfc_no"], o["rfc_no"])
	}
	code, d := e.do("GET", "/api/v1/projects/demo/rfcs/2", e.token, false, nil)
	if code != 200 || d["task_id"] != "plan-b" || d["content"] != "B" {
		t.Fatalf("rfc lookup: %d %v", code, d)
	}
	if code, _ := e.do("POST", "/api/v1/documents", e.token, false, map[string]any{"task_id": "x", "project": "demo", "content": "x", "kind": "rfc", "rfc_no": 9}); code != 400 {
		t.Fatalf("agent-chosen rfc_no: %d", code)
	}
	// A task references an RFC; list by rfc_no finds it.
	e.do("POST", "/api/v1/documents", e.token, false, map[string]any{"task_id": "T-9", "project": "demo", "content": "t", "rfc_no": 2})
	req := httptest.NewRequest("GET", "/api/v1/documents?project=demo&rfc_no=2&kind=task", nil)
	req.Header.Set("Authorization", "Bearer "+e.token)
	w := httptest.NewRecorder()
	e.s.ServeHTTP(w, req)
	var list []map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &list)
	if len(list) != 1 || list[0]["task_id"] != "T-9" {
		t.Fatalf("tasks by rfc: %s", w.Body.String())
	}
}

func TestIdempotencyAndTokens(t *testing.T) {
	e := setup(t)
	doc := map[string]any{"task_id": "T-1", "project": "demo", "content": "a"}
	c1, d1 := e.do("POST", "/api/v1/documents", e.token, false, doc, "Idempotency-Key", "k1")
	c2, d2 := e.do("POST", "/api/v1/documents", e.token, false, doc, "Idempotency-Key", "k1")
	if c1 != 201 || c2 != 201 || d1["id"] != d2["id"] {
		t.Fatalf("idempotency: %d %d", c1, c2)
	}
	if code, _ := e.do("POST", "/api/v1/documents", e.roToken, false, doc); code != 403 {
		t.Fatalf("read-only write: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/documents", "wr_dead", false, doc); code != 401 {
		t.Fatalf("revoked: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/documents", "", false, doc); code != 401 {
		t.Fatalf("no token: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/documents", "wr_scoped", false, doc); code != 403 {
		t.Fatalf("scoped token, other project: %d", code)
	}
	doc["project"] = "only-this"
	if code, _ := e.do("POST", "/api/v1/documents", "wr_scoped", false, doc); code != 201 {
		t.Fatalf("scoped token, own project: %d", code)
	}
}

func TestTokenLifecycleStoresOnlyHash(t *testing.T) {
	e := setup(t)
	code, d := e.do("POST", "/api/ui/tokens", "", true, map[string]any{"name": "ci", "write": true, "expires_days": 7})
	raw, _ := d["token"].(string)
	if code != 201 || !strings.HasPrefix(raw, "wr_") {
		t.Fatalf("create token: %d %v", code, d)
	}
	var n int
	e.s.db.QueryRow(context.Background(), `select count(*) from api_tokens where hash=$1 and expires_at > now() + interval '6 days'`, sha256hex(raw)).Scan(&n)
	if n != 1 {
		t.Fatal("hash not stored or expiry not set")
	}
	if c, _ := e.do("GET", "/api/v1/documents", raw, false, nil); c != 200 {
		t.Fatalf("new token: %d", c)
	}
	if c, _ := e.do("DELETE", "/api/ui/tokens/"+d["id"].(string), "", true, nil); c != 204 {
		t.Fatalf("revoke: %d", c)
	}
	if c, _ := e.do("GET", "/api/v1/documents", raw, false, nil); c != 401 {
		t.Fatalf("revoked token still works: %d", c)
	}
}

func TestChangesRequestedFeedbackReachesAgent(t *testing.T) {
	e := setup(t)
	_, d := e.do("POST", "/api/v1/documents", e.token, false, map[string]any{"task_id": "T-1", "project": "demo", "content": "a"})
	id := d["id"].(string)
	e.do("POST", "/api/ui/documents/"+id+"/comments", "", true, map[string]any{"body": "fix the scope section"})
	if c, _ := e.do("POST", "/api/ui/documents/"+id+"/decision", "", true, map[string]any{"decision": "request_changes", "revision": 1}); c != 400 {
		t.Fatalf("reason must be required: %d", c)
	}
	e.do("POST", "/api/ui/documents/"+id+"/decision", "", true, map[string]any{"decision": "request_changes", "reason": "scope unclear", "revision": 1})
	_, g := e.do("GET", "/api/v1/projects/demo/documents/T-1", e.token, false, nil)
	dec := g["decision"].(map[string]any)
	cm := g["comments"].([]any)
	if g["status"] != "changes_requested" || dec["reason"] != "scope unclear" || len(cm) != 1 {
		t.Fatalf("agent view: %v", g)
	}
}

func TestSafeNext(t *testing.T) {
	for in, want := range map[string]string{"/": "/", "/#/d/1": "/#/d/1", "//evil.com": "/", "https://evil.com": "/", "/\\evil": "/", "": "/"} {
		if got := safeNext(in); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", in, got, want)
		}
	}
	_ = time.Second
}
