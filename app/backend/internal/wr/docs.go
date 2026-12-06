package wr

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	taskRe = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
)

const maxContent = 1 << 20

type Decision struct {
	Revision int       `json:"revision"`
	Status   string    `json:"status"`
	Reason   string    `json:"reason"`
	Reviewer string    `json:"reviewer"`
	At       time.Time `json:"at"`
}

type Comment struct {
	ID       int64     `json:"id"`
	Revision int       `json:"revision"`
	Body     string    `json:"body"`
	Author   string    `json:"author"`
	Resolved bool      `json:"resolved"`
	At       time.Time `json:"at"`
}

type Revision struct {
	Rev        int       `json:"rev"`
	Content    string    `json:"content"`
	Author     string    `json:"author"`
	At         time.Time `json:"at"`
	Outcome    string    `json:"outcome,omitempty"` // last decision on this revision
	Superseded bool      `json:"superseded"`        // approved, but a newer revision exists
}

// DocView is what both the agent API and the dashboard read.
type DocView struct {
	ID                string     `json:"id"`
	URL               string     `json:"url"`
	Project           string     `json:"project"`
	TaskID            string     `json:"task_id"`
	Kind              string     `json:"kind"`
	RfcNo             *int       `json:"rfc_no"`
	Status            string     `json:"status"`
	CurrentRevision   int        `json:"current_revision"`
	ApprovedRevision  *int       `json:"approved_revision"`
	ApprovedIsCurrent bool       `json:"approved_is_current"`
	UpdatedAt         time.Time  `json:"updated_at"`
	OpenComments      int        `json:"open_comments"`
	Content           string     `json:"content,omitempty"`
	Decision          *Decision  `json:"decision"` // latest decision; compare its revision with current_revision
	Comments          []Comment  `json:"comments,omitempty"`
	Decisions         []Decision `json:"decisions,omitempty"`
	Revisions         []Revision `json:"revisions,omitempty"`
}

const docCols = `d.id,p.slug,d.task_id,d.kind,d.rfc_no,d.status,d.current_rev,d.approved_rev,d.updated_at,
	(select count(*) from comments c where c.document_id=d.id and not c.resolved)`

func (s *Server) scanDoc(row pgx.Row) (*DocView, error) {
	d := &DocView{}
	if err := row.Scan(&d.ID, &d.Project, &d.TaskID, &d.Kind, &d.RfcNo, &d.Status, &d.CurrentRevision, &d.ApprovedRevision, &d.UpdatedAt, &d.OpenComments); err != nil {
		return nil, err
	}
	d.URL = s.cfg.AppURL + "/workspace/" + d.ID
	d.ApprovedIsCurrent = d.Status == "approved" && d.ApprovedRevision != nil && *d.ApprovedRevision == d.CurrentRevision
	return d, nil
}

// loadDoc returns one document with current content, comments and decisions. full adds every revision body.
func (s *Server) loadDoc(ctx context.Context, full bool, where string, args ...any) (*DocView, error) {
	d, err := s.scanDoc(s.db.QueryRow(ctx, `select `+docCols+` from documents d join projects p on p.id=d.project_id where `+where, args...))
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `select x.rev,x.status,x.reason,coalesce(u.email,''),x.created_at from decisions x left join users u on u.id=x.reviewer_id where x.document_id=$1 order by x.id`, d.ID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var x Decision
		if err := rows.Scan(&x.Revision, &x.Status, &x.Reason, &x.Reviewer, &x.At); err != nil {
			rows.Close()
			return nil, err
		}
		d.Decisions = append(d.Decisions, x)
	}
	rows.Close()
	if n := len(d.Decisions); n > 0 {
		last := d.Decisions[n-1]
		d.Decision = &last
	}
	crows, err := s.db.Query(ctx, `select c.id,c.rev,c.body,coalesce(u.email,''),c.resolved,c.created_at from comments c left join users u on u.id=c.author_id where c.document_id=$1 order by c.id`, d.ID)
	if err != nil {
		return nil, err
	}
	for crows.Next() {
		var c Comment
		if err := crows.Scan(&c.ID, &c.Revision, &c.Body, &c.Author, &c.Resolved, &c.At); err != nil {
			crows.Close()
			return nil, err
		}
		d.Comments = append(d.Comments, c)
	}
	crows.Close()
	rrows, err := s.db.Query(ctx, `select rev,content,author,created_at from revisions where document_id=$1 order by rev`, d.ID)
	if err != nil {
		return nil, err
	}
	for rrows.Next() {
		var r Revision
		if err := rrows.Scan(&r.Rev, &r.Content, &r.Author, &r.At); err != nil {
			rrows.Close()
			return nil, err
		}
		for _, x := range d.Decisions {
			if x.Revision == r.Rev {
				r.Outcome = x.Status
			}
		}
		r.Superseded = r.Outcome == "approved" && r.Rev < d.CurrentRevision
		if r.Rev == d.CurrentRevision {
			d.Content = r.Content
		}
		if full {
			d.Revisions = append(d.Revisions, r)
		}
	}
	rrows.Close()
	if !full {
		d.Decisions = nil
	}
	return d, nil
}

type listFilter struct {
	project, status, kind string
	rfcNo                 int
}

func (s *Server) listDocs(ctx context.Context, f listFilter) ([]DocView, error) {
	q, args := `select `+docCols+` from documents d join projects p on p.id=d.project_id where true`, []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		q += " and " + strings.Replace(cond, "?", "$"+strconv.Itoa(len(args)), 1)
	}
	if f.project != "" {
		add("p.slug=?", f.project)
	}
	if f.status != "" {
		add("d.status=?", f.status)
	}
	if f.kind != "" {
		add("d.kind=?", f.kind)
	}
	if f.rfcNo > 0 {
		add("d.rfc_no=?", f.rfcNo)
	}
	rows, err := s.db.Query(ctx, q+` order by d.updated_at desc limit 200`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DocView{}
	for rows.Next() {
		d, err := s.scanDoc(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

func filterFrom(r *http.Request) (listFilter, error) {
	q := r.URL.Query()
	f := listFilter{project: strings.ToLower(q.Get("project")), status: q.Get("status"), kind: q.Get("kind")}
	if v := q.Get("rfc_no"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return f, bad("rfc_no must be a positive integer")
		}
		f.rfcNo = n
	}
	return f, nil
}

// Agent API.

type upsertReq struct {
	TaskID       string `json:"task_id"`
	Project      string `json:"project"`
	Content      string `json:"content"`
	Kind         string `json:"kind"`
	RfcNo        *int   `json:"rfc_no"`
	BaseRevision *int   `json:"base_revision"`
}

func (rq *upsertReq) validate() error {
	rq.Project = strings.ToLower(strings.TrimSpace(rq.Project))
	switch {
	case !slugRe.MatchString(rq.Project):
		return bad("project must match [a-z0-9][a-z0-9-]{0,62}")
	case !taskRe.MatchString(rq.TaskID):
		return bad("task_id must match [A-Za-z0-9._:-]{1,128}")
	}
	if rq.Kind == "" {
		rq.Kind = "task"
	}
	switch {
	case rq.Kind != "task" && rq.Kind != "rfc":
		return bad("kind must be task or rfc")
	case strings.TrimSpace(rq.Content) == "":
		return bad("content is required")
	case len(rq.Content) > maxContent:
		return bad("content exceeds 1 MiB")
	case !utf8.ValidString(rq.Content) || strings.ContainsRune(rq.Content, 0):
		return bad("content must be valid UTF-8 without NUL bytes")
	case rq.RfcNo != nil && *rq.RfcNo < 1:
		return bad("rfc_no must be a positive integer")
	case rq.BaseRevision != nil && *rq.BaseRevision < 0:
		return bad("base_revision must be 0 or more")
	}
	return nil
}

func stale(cur int) *apiErr {
	return &apiErr{Status: 409, Msg: "base_revision is missing or stale; read the document and resubmit", Extra: map[string]any{"current_revision": cur}}
}

// upsert writes a new revision (or creates the document). It returns the document id and whether a revision was created.
func (s *Server) upsert(ctx context.Context, rq *upsertReq, author string) (docID string, created bool, err error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)
	var pid string
	if err = tx.QueryRow(ctx, `insert into projects(slug) values($1) on conflict(slug) do update set slug=excluded.slug returning id`, rq.Project).Scan(&pid); err != nil {
		return
	}
	var cur int
	var kind string
	var rfcNo *int
	err = tx.QueryRow(ctx, `select id,current_rev,kind,rfc_no from documents where project_id=$1 and task_id=$2 for update`, pid, rq.TaskID).Scan(&docID, &cur, &kind, &rfcNo)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if rq.BaseRevision != nil && *rq.BaseRevision != 0 {
			return "", false, stale(0)
		}
		ref := rq.RfcNo
		if rq.Kind == "rfc" {
			if rq.RfcNo != nil {
				return "", false, bad("rfc_no is allocated by the server for kind rfc")
			}
			var n int
			if err = tx.QueryRow(ctx, `update projects set rfc_seq=rfc_seq+1 where id=$1 returning rfc_seq`, pid).Scan(&n); err != nil {
				return
			}
			ref = &n
		}
		if err = tx.QueryRow(ctx, `insert into documents(project_id,task_id,kind,rfc_no) values($1,$2,$3,$4) returning id`, pid, rq.TaskID, rq.Kind, ref).Scan(&docID); err != nil {
			return
		}
		if _, err = tx.Exec(ctx, `insert into revisions(document_id,rev,content,author) values($1,1,$2,$3)`, docID, rq.Content, author); err != nil {
			return
		}
		created = true
	case err != nil:
		return
	default:
		if rq.Kind != kind {
			return "", false, bad("kind cannot change after creation")
		}
		if rq.BaseRevision == nil || *rq.BaseRevision != cur {
			return "", false, stale(cur)
		}
		if kind == "rfc" && rq.RfcNo != nil && (rfcNo == nil || *rq.RfcNo != *rfcNo) {
			return "", false, bad("rfc_no of an rfc cannot be changed")
		}
		var old string
		if err = tx.QueryRow(ctx, `select content from revisions where document_id=$1 and rev=$2`, docID, cur).Scan(&old); err != nil {
			return
		}
		if old == rq.Content { // no-op resubmit: keep status, only a changed task reference is saved
			if kind == "task" && rq.RfcNo != nil {
				_, err = tx.Exec(ctx, `update documents set rfc_no=$2 where id=$1 and rfc_no is distinct from $2`, docID, *rq.RfcNo)
			}
			break
		}
		if _, err = tx.Exec(ctx, `insert into revisions(document_id,rev,content,author) values($1,$2,$3,$4)`, docID, cur+1, rq.Content, author); err != nil {
			return
		}
		if _, err = tx.Exec(ctx, `update documents set current_rev=$2, status='submitted', rfc_no=coalesce($3, rfc_no), updated_at=now() where id=$1`, docID, cur+1, rq.RfcNo); err != nil {
			return
		}
		created = true
	}
	if err != nil {
		return
	}
	err = tx.Commit(ctx)
	return
}

type idemRow struct {
	status int
	body   []byte
}

func (s *Server) v1Upsert(w http.ResponseWriter, r *http.Request, t *tokenInfo) {
	var rq upsertReq
	if !readJSON(w, r, &rq) {
		return
	}
	if err := rq.validate(); err != nil {
		fail(w, err)
		return
	}
	if !t.allows(rq.Project) {
		fail(w, &apiErr{Status: 403, Msg: "token is not scoped to this project"})
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if len(key) > 200 {
		fail(w, bad("Idempotency-Key is too long"))
		return
	}
	ctx := r.Context()
	if key != "" {
		var prev idemRow
		if err := s.db.QueryRow(ctx, `select status,body from idempotency where token_id=$1 and key=$2`, t.ID, key).Scan(&prev.status, &prev.body); err == nil {
			w.Header().Set("Idempotent-Replay", "true")
			writeRaw(w, prev.status, prev.body)
			return
		}
	}
	id, created, err := s.upsert(ctx, &rq, t.actor())
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		err = &apiErr{Status: 409, Msg: "concurrent write, retry"}
	}
	if err != nil {
		fail(w, err)
		return
	}
	d, err := s.loadDoc(ctx, false, "d.id=$1", id)
	if err != nil {
		fail(w, err)
		return
	}
	d.Content = ""
	status := 200
	if created && d.CurrentRevision == 1 {
		status = 201
	}
	body, _ := json.Marshal(struct {
		*DocView
		RevisionCreated bool `json:"revision_created"`
	}{d, created})
	if key != "" {
		_, _ = s.db.Exec(ctx, `insert into idempotency(token_id,key,status,body) values($1,$2,$3,$4) on conflict do nothing`, t.ID, key, status, body)
	}
	if created {
		s.audit(ctx, t.actor(), "document.revision", id, map[string]any{"project": d.Project, "task_id": d.TaskID, "revision": d.CurrentRevision})
		s.notify("wreview: "+d.Project+"/"+d.TaskID+" r"+strconv.Itoa(d.CurrentRevision)+" submitted", "Review: "+d.URL)
	}
	writeRaw(w, status, body)
}

func (s *Server) v1Get(w http.ResponseWriter, r *http.Request, t *tokenInfo) {
	project := strings.ToLower(r.PathValue("project"))
	if !t.allows(project) {
		fail(w, &apiErr{Status: 403, Msg: "token is not scoped to this project"})
		return
	}
	d, err := s.loadDoc(r.Context(), false, "p.slug=$1 and d.task_id=$2", project, r.PathValue("task_id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, d)
}

func (s *Server) v1Rfc(w http.ResponseWriter, r *http.Request, t *tokenInfo) {
	project := strings.ToLower(r.PathValue("project"))
	n, err := strconv.Atoi(r.PathValue("rfc_no"))
	if err != nil || n < 1 {
		fail(w, bad("rfc_no must be a positive integer"))
		return
	}
	if !t.allows(project) {
		fail(w, &apiErr{Status: 403, Msg: "token is not scoped to this project"})
		return
	}
	d, err := s.loadDoc(r.Context(), false, "p.slug=$1 and d.kind='rfc' and d.rfc_no=$2", project, n)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, d)
}

func (s *Server) v1List(w http.ResponseWriter, r *http.Request, t *tokenInfo) {
	f, err := filterFrom(r)
	if err != nil {
		fail(w, err)
		return
	}
	if t.Project != nil {
		if f.project != "" && f.project != *t.Project {
			fail(w, &apiErr{Status: 403, Msg: "token is not scoped to this project"})
			return
		}
		f.project = *t.Project
	}
	docs, err := s.listDocs(r.Context(), f)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, docs)
}
