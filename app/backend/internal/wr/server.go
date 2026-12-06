package wr

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/smtp"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Server struct {
	cfg Config
	db  *pgxpool.Pool
	rl  *limiter
	mux *http.ServeMux
}

func New(cfg Config, db *pgxpool.Pool) *Server {
	s := &Server{cfg: cfg, db: db, rl: newLimiter(cfg.ReadLimit, cfg.WriteLimit)}
	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", s.health)

	m.HandleFunc("GET /auth/start", s.authStart)
	m.HandleFunc("GET /auth/callback", s.authCallback)
	m.HandleFunc("GET /auth/dev", s.authDev)
	m.HandleFunc("POST /auth/logout", s.logout)

	m.HandleFunc("GET /api/ui/me", s.ui(s.uiMe))
	m.HandleFunc("GET /api/ui/projects", s.ui(s.uiProjects))
	m.HandleFunc("GET /api/ui/documents", s.ui(s.uiList))
	m.HandleFunc("GET /api/ui/documents/{id}", s.ui(s.uiGet))
	m.HandleFunc("POST /api/ui/documents/{id}/decision", s.ui(s.uiDecision))
	m.HandleFunc("POST /api/ui/documents/{id}/comments", s.ui(s.uiComment))
	m.HandleFunc("POST /api/ui/comments/{id}/resolve", s.ui(s.uiResolve))
	m.HandleFunc("GET /api/ui/tokens", s.ui(s.uiTokenList))
	m.HandleFunc("POST /api/ui/tokens", s.ui(s.uiTokenCreate))
	m.HandleFunc("DELETE /api/ui/tokens/{id}", s.ui(s.uiTokenRevoke))

	m.HandleFunc("POST /api/v1/documents", s.agent(true, s.v1Upsert))
	m.HandleFunc("GET /api/v1/documents", s.agent(false, s.v1List))
	m.HandleFunc("GET /api/v1/projects/{project}/documents/{task_id}", s.agent(false, s.v1Get))
	m.HandleFunc("GET /api/v1/projects/{project}/rfcs/{rfc_no}", s.agent(false, s.v1Rfc))

	m.Handle("/", s.static())
	s.mux = m
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	// No remote images: submitted Markdown must not be able to load tracking pixels.
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	if s.secureCookies() {
		h.Set("Strict-Transport-Security", "max-age=31536000")
	}
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("panic: %v", rec)
			writeJSON(w, 500, map[string]string{"error": "internal error"})
		}
	}()
	s.mux.ServeHTTP(w, r)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.db.Ping(r.Context()); err != nil {
		writeJSON(w, 503, map[string]string{"status": "database unavailable"})
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// static serves the built frontend; unknown paths fall back to index.html (hash routing needs only "/").
func (s *Server) static() http.Handler {
	fs := http.FileServer(http.Dir(s.cfg.StaticDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/auth/") {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		if _, err := os.Stat(s.cfg.StaticDir); err != nil {
			http.NotFound(w, r)
			return
		}
		if st, err := os.Stat(filepath.Join(s.cfg.StaticDir, filepath.Clean("/"+r.URL.Path))); err != nil || st.IsDir() {
			r.URL.Path = "/"
		}
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		fs.ServeHTTP(w, r)
	})
}

func (s *Server) audit(ctx context.Context, actor, action, target string, detail any) {
	b, _ := json.Marshal(detail)
	if _, err := s.db.Exec(ctx, `insert into audit(actor,action,target,detail) values($1,$2,$3,$4)`, actor, action, target, b); err != nil {
		log.Printf("audit: %v", err)
	}
}

// notify mails NOTIFY_EMAIL when a revision is submitted. No-op unless SMTP is configured.
// shortcut: STARTTLS on port 587 only (net/smtp); implicit TLS on 465 is not supported.
func (s *Server) notify(subject, body string) {
	c := s.cfg
	if c.SMTPHost == "" || c.NotifyEmail == "" || c.MailFrom == "" {
		return
	}
	go func() {
		var auth smtp.Auth
		if c.SMTPUser != "" {
			auth = smtp.PlainAuth("", c.SMTPUser, c.SMTPPass, c.SMTPHost)
		}
		msg := "From: " + c.MailFrom + "\r\nTo: " + c.NotifyEmail + "\r\nSubject: " + subject + "\r\n\r\n" + body + "\r\n"
		if err := smtp.SendMail(c.SMTPHost+":"+c.SMTPPort, auth, c.MailFrom, []string{c.NotifyEmail}, []byte(msg)); err != nil {
			log.Printf("notify: %v", err)
		}
	}()
}

// Janitor drops expired sessions and idempotency keys older than 7 days. Blocks until ctx ends.
func (s *Server) Janitor(ctx context.Context) {
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			_, _ = s.db.Exec(ctx, `delete from sessions where expires_at < now()`)
			_, _ = s.db.Exec(ctx, `delete from idempotency where created_at < now() - interval '7 days'`)
		}
	}
}
