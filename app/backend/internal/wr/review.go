package wr

import (
	"net/http"
	"strconv"
	"strings"
)

// Review endpoints. Reached only through s.ui: a signed-in human, never an agent token.

func (s *Server) uiMe(w http.ResponseWriter, _ *http.Request, u *user) {
	writeJSON(w, 200, map[string]string{"email": u.Email, "name": u.Name})
}

func (s *Server) uiProjects(w http.ResponseWriter, r *http.Request, _ *user) {
	rows, err := s.db.Query(r.Context(), `select slug from projects order by slug`)
	if err != nil {
		fail(w, err)
		return
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var slug string
		if err := rows.Scan(&slug); err != nil {
			fail(w, err)
			return
		}
		out = append(out, slug)
	}
	writeJSON(w, 200, out)
}

func (s *Server) uiList(w http.ResponseWriter, r *http.Request, _ *user) {
	f, err := filterFrom(r)
	if err != nil {
		fail(w, err)
		return
	}
	docs, err := s.listDocs(r.Context(), f)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, docs)
}

func (s *Server) uiGet(w http.ResponseWriter, r *http.Request, _ *user) {
	d, err := s.loadDoc(r.Context(), true, "d.id=$1", r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, d)
}

type decisionReq struct {
	Decision string `json:"decision"` // approve | reject | request_changes
	Reason   string `json:"reason"`
	Revision int    `json:"revision"`
}

var decisionStatus = map[string]string{"approve": "approved", "reject": "rejected", "request_changes": "changes_requested"}

func (s *Server) uiDecision(w http.ResponseWriter, r *http.Request, u *user) {
	var rq decisionReq
	if !readJSON(w, r, &rq) {
		return
	}
	status, ok := decisionStatus[rq.Decision]
	rq.Reason = strings.TrimSpace(rq.Reason)
	switch {
	case !ok:
		fail(w, bad("decision must be approve, reject or request_changes"))
		return
	case status != "approved" && rq.Reason == "":
		fail(w, bad("a reason is required to reject or request changes"))
		return
	case len(rq.Reason) > 10000:
		fail(w, bad("reason is too long"))
		return
	}
	id := r.PathValue("id")
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	var cur int
	if err := tx.QueryRow(r.Context(), `select current_rev from documents where id=$1 for update`, id).Scan(&cur); err != nil {
		fail(w, err)
		return
	}
	if rq.Revision != cur { // a decision only ever applies to the revision the reviewer was reading
		fail(w, &apiErr{Status: 409, Msg: "the document has a newer revision; reload and review it", Extra: map[string]any{"current_revision": cur}})
		return
	}
	if _, err := tx.Exec(r.Context(), `insert into decisions(document_id,rev,status,reason,reviewer_id) values($1,$2,$3,$4,$5)`, id, cur, status, rq.Reason, u.ID); err != nil {
		fail(w, err)
		return
	}
	if _, err := tx.Exec(r.Context(), `update documents set status=$2, approved_rev=case when $2='approved' then $3 else approved_rev end, updated_at=now() where id=$1`, id, status, cur); err != nil {
		fail(w, err)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		fail(w, err)
		return
	}
	s.audit(r.Context(), "user:"+u.Email, "document."+status, id, map[string]any{"revision": cur})
	s.uiGet(w, r, u)
}

type commentReq struct {
	Body     string `json:"body"`
	Revision int    `json:"revision"` // 0 = current
}

func (s *Server) uiComment(w http.ResponseWriter, r *http.Request, u *user) {
	var rq commentReq
	if !readJSON(w, r, &rq) {
		return
	}
	rq.Body = strings.TrimSpace(rq.Body)
	if rq.Body == "" || len(rq.Body) > 10000 {
		fail(w, bad("comment body is required (max 10000 characters)"))
		return
	}
	id := r.PathValue("id")
	var cur int
	if err := s.db.QueryRow(r.Context(), `select current_rev from documents where id=$1`, id).Scan(&cur); err != nil {
		fail(w, err)
		return
	}
	if rq.Revision == 0 {
		rq.Revision = cur
	}
	if rq.Revision < 1 || rq.Revision > cur {
		fail(w, bad("revision does not exist"))
		return
	}
	if _, err := s.db.Exec(r.Context(), `insert into comments(document_id,rev,body,author_id) values($1,$2,$3,$4)`, id, rq.Revision, rq.Body, u.ID); err != nil {
		fail(w, err)
		return
	}
	s.audit(r.Context(), "user:"+u.Email, "comment.create", id, map[string]any{"revision": rq.Revision})
	s.uiGet(w, r, u)
}

func (s *Server) uiResolve(w http.ResponseWriter, r *http.Request, u *user) {
	var rq struct {
		Resolved bool `json:"resolved"`
	}
	if !readJSON(w, r, &rq) {
		return
	}
	cid, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		fail(w, bad("invalid comment id"))
		return
	}
	var docID string
	if err := s.db.QueryRow(r.Context(), `update comments set resolved=$2 where id=$1 returning document_id`, cid, rq.Resolved).Scan(&docID); err != nil {
		fail(w, err)
		return
	}
	d, err := s.loadDoc(r.Context(), true, "d.id=$1", docID)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, d)
}
