package wr

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

type tokenInfo struct {
	ID, Name string
	CanWrite bool
	Project  *string // nil = all projects
}

func (t *tokenInfo) actor() string { return "token:" + t.Name }

// allows reports whether the token may touch the project.
func (t *tokenInfo) allows(project string) bool { return t.Project == nil || *t.Project == project }

// limiter is a fixed one-minute window per token. shortcut: in memory, per instance; move to a shared store if scaled out.
type limiter struct {
	mu          sync.Mutex
	read, write int
	win         map[string]*window
}
type window struct {
	start time.Time
	r, w  int
}

func newLimiter(read, write int) *limiter {
	return &limiter{read: read, write: write, win: map[string]*window{}}
}

func (l *limiter) allow(id string, write bool) bool {
	limit := l.read
	if write {
		limit = l.write
	}
	if limit <= 0 {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	w := l.win[id]
	if w == nil || time.Since(w.start) >= time.Minute {
		w = &window{start: time.Now()}
		l.win[id] = w
	}
	if write {
		w.w++
		return w.w <= limit
	}
	w.r++
	return w.r <= limit
}

// agent wraps /api/v1 endpoints: Bearer token auth, write scope, per-token rate limit.
func (s *Server) agent(write bool, h func(http.ResponseWriter, *http.Request, *tokenInfo)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || raw == "" {
			fail(w, &apiErr{Status: 401, Msg: "missing bearer token"})
			return
		}
		t := &tokenInfo{}
		err := s.db.QueryRow(r.Context(), `select id,name,can_write,project_slug from api_tokens
			where hash=$1 and revoked_at is null and (expires_at is null or expires_at>now())`, sha256hex(raw)).Scan(&t.ID, &t.Name, &t.CanWrite, &t.Project)
		if err != nil {
			fail(w, &apiErr{Status: 401, Msg: "invalid, expired or revoked token"})
			return
		}
		if write && !t.CanWrite {
			fail(w, &apiErr{Status: 403, Msg: "token is read-only"})
			return
		}
		if !s.rl.allow(t.ID, write) {
			w.Header().Set("Retry-After", "60")
			fail(w, &apiErr{Status: 429, Msg: "rate limit exceeded"})
			return
		}
		_, _ = s.db.Exec(r.Context(), `update api_tokens set last_used_at=now() where id=$1 and (last_used_at is null or last_used_at < now()-interval '1 minute')`, t.ID)
		h(w, r, t)
	}
}

// Token management (UI, session only).

type tokenReq struct {
	Name        string `json:"name"`
	Write       bool   `json:"write"`
	Project     string `json:"project"`
	ExpiresDays int    `json:"expires_days"`
}

func (s *Server) uiTokenCreate(w http.ResponseWriter, r *http.Request, u *user) {
	var rq tokenReq
	if !readJSON(w, r, &rq) {
		return
	}
	rq.Name = strings.TrimSpace(rq.Name)
	if rq.Name == "" || len(rq.Name) > 80 {
		fail(w, bad("name is required (max 80 characters)"))
		return
	}
	var project *string
	if p := strings.ToLower(strings.TrimSpace(rq.Project)); p != "" {
		if !slugRe.MatchString(p) {
			fail(w, bad("project must match [a-z0-9][a-z0-9-]{0,62}"))
			return
		}
		project = &p
	}
	if rq.ExpiresDays < 0 || rq.ExpiresDays > 365 {
		fail(w, bad("expires_days must be 0 (never) to 365"))
		return
	}
	raw := "wr_" + randToken(32)
	var id string
	err := s.db.QueryRow(r.Context(), `insert into api_tokens(name,hash,can_write,project_slug,created_by,expires_at)
		values($1,$2,$3,$4,$5, case when $6::int > 0 then now() + make_interval(days => $6::int) end) returning id`,
		rq.Name, sha256hex(raw), rq.Write, project, u.ID, rq.ExpiresDays).Scan(&id)
	if err != nil {
		fail(w, err)
		return
	}
	s.audit(r.Context(), "user:"+u.Email, "token.create", id, map[string]any{"name": rq.Name, "write": rq.Write, "project": project})
	writeJSON(w, 201, map[string]any{"id": id, "token": raw}) // shown once; only the hash is stored
}

func (s *Server) uiTokenList(w http.ResponseWriter, r *http.Request, _ *user) {
	rows, err := s.db.Query(r.Context(), `select id,name,can_write,project_slug,expires_at,revoked_at,last_used_at,created_at from api_tokens order by created_at desc`)
	if err != nil {
		fail(w, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name string
		var write bool
		var project *string
		var exp, rev, used *time.Time
		var created time.Time
		if err := rows.Scan(&id, &name, &write, &project, &exp, &rev, &used, &created); err != nil {
			fail(w, err)
			return
		}
		out = append(out, map[string]any{"id": id, "name": name, "write": write, "project": project, "expires_at": exp, "revoked_at": rev, "last_used_at": used, "created_at": created})
	}
	writeJSON(w, 200, out)
}

func (s *Server) uiTokenRevoke(w http.ResponseWriter, r *http.Request, u *user) {
	id := r.PathValue("id")
	tag, err := s.db.Exec(r.Context(), `update api_tokens set revoked_at=now() where id=$1 and revoked_at is null`, id)
	if err != nil {
		fail(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, &apiErr{Status: 404, Msg: "token not found or already revoked"})
		return
	}
	s.audit(r.Context(), "user:"+u.Email, "token.revoke", id, nil)
	w.WriteHeader(204)
}
