package wr

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Sign-in is SENTRA OAuth 2.0 authorization code + PKCE (S256), public client, same flow as dnotes.
// After sign-in wreview keeps its own session cookie; the SENTRA refresh token is revoked at once.

const (
	sessionCookie = "wr_session"
	pkceCookie    = "wr_pkce"
	permReview    = "review" // SENTRA permission that allows access; role "admin" also qualifies
)

var hc = &http.Client{Timeout: 10 * time.Second}

type user struct{ ID, Email, Name string }

type sentraInfo struct {
	AuthID        string   `json:"auth_id"`
	Email         string   `json:"email"`
	EmailVerified bool     `json:"email_verified"`
	Name          string   `json:"name"`
	Roles         []string `json:"roles"`
	Permissions   []string `json:"permissions"`
}

type sentraErr struct {
	Status int
	Code   string
}

func (e *sentraErr) Error() string { return e.Code }

func (s *Server) secureCookies() bool { return strings.HasPrefix(s.cfg.AppURL, "https://") }

func (s *Server) redirectURI() string { return s.cfg.AppURL + "/auth/callback" }

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// safeNext only lets relative, same-site paths through as post-login targets.
func safeNext(n string) string {
	if !strings.HasPrefix(n, "/") || strings.HasPrefix(n, "//") || strings.HasPrefix(n, "/\\") {
		return "/"
	}
	return n
}

func (s *Server) sentraPost(path string, form url.Values, out any) error {
	res, err := hc.PostForm(s.cfg.SentraURL+path, form)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var body struct {
		Error string `json:"error"`
	}
	raw := json.NewDecoder(res.Body)
	if res.StatusCode >= 400 {
		_ = raw.Decode(&body)
		return &sentraErr{res.StatusCode, body.Error}
	}
	if out == nil {
		return nil
	}
	return raw.Decode(out)
}

func (s *Server) exchangeCode(code, verifier string) (access, refresh string, err error) {
	f := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {s.redirectURI()}, "client_id": {s.cfg.SentraClientID}, "code_verifier": {verifier}}
	if s.cfg.SentraClientSecret != "" {
		f.Set("client_secret", s.cfg.SentraClientSecret)
	}
	var t struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err = s.sentraPost("/oauth/token", f, &t); err != nil {
		return
	}
	return t.AccessToken, t.RefreshToken, nil
}

func (s *Server) userInfo(access string) (*sentraInfo, error) {
	req, _ := http.NewRequest("GET", s.cfg.SentraURL+"/oauth/userinfo", nil)
	req.Header.Set("Authorization", "Bearer "+access)
	res, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		return nil, &sentraErr{res.StatusCode, "userinfo_error"}
	}
	var i sentraInfo
	if err := json.NewDecoder(res.Body).Decode(&i); err != nil {
		return nil, err
	}
	return &i, nil
}

func (s *Server) loginRedirect(w http.ResponseWriter, r *http.Request, code string) {
	http.Redirect(w, r, s.cfg.AppURL+"/?error="+url.QueryEscape(code), http.StatusSeeOther)
}

func (s *Server) authStart(w http.ResponseWriter, r *http.Request) {
	if s.cfg.SentraURL == "" {
		s.loginRedirect(w, r, "not_configured")
		return
	}
	state, verifier := randToken(24), randToken(48)
	sum := sha256.Sum256([]byte(verifier))
	b, _ := json.Marshal(map[string]string{"state": state, "verifier": verifier, "next": safeNext(r.URL.Query().Get("next"))})
	http.SetCookie(w, &http.Cookie{Name: pkceCookie, Value: base64.RawURLEncoding.EncodeToString(b), Path: "/auth/callback", MaxAge: 600, HttpOnly: true, Secure: s.secureCookies(), SameSite: http.SameSiteLaxMode})
	q := url.Values{"response_type": {"code"}, "client_id": {s.cfg.SentraClientID}, "redirect_uri": {s.redirectURI()}, "scope": {"openid profile email"},
		"state": {state}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}
	http.Redirect(w, r, s.cfg.SentraURL+"/oauth/authorize?"+q.Encode(), http.StatusSeeOther)
}

func (s *Server) authCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var saved struct{ State, Verifier, Next string }
	if c, err := r.Cookie(pkceCookie); err == nil {
		if raw, err := base64.RawURLEncoding.DecodeString(c.Value); err == nil {
			var m map[string]string
			if json.Unmarshal(raw, &m) == nil {
				saved.State, saved.Verifier, saved.Next = m["state"], m["verifier"], m["next"]
			}
		}
	}
	http.SetCookie(w, &http.Cookie{Name: pkceCookie, Path: "/auth/callback", MaxAge: -1})
	if e := q.Get("error"); e != "" {
		log.Printf("SENTRA refused sign-in: %s", e)
		s.loginRedirect(w, r, "denied")
		return
	}
	state, code := q.Get("state"), q.Get("code")
	if saved.State == "" || code == "" || subtle.ConstantTimeCompare([]byte(state), []byte(saved.State)) != 1 {
		s.loginRedirect(w, r, "state")
		return
	}
	access, refresh, err := s.exchangeCode(code, saved.Verifier)
	var info *sentraInfo
	if err == nil {
		info, err = s.userInfo(access)
	}
	if refresh != "" {
		_ = s.sentraPost("/oauth/revoke", url.Values{"token": {refresh}, "client_id": {s.cfg.SentraClientID}}, nil)
	}
	if err != nil {
		var se *sentraErr
		log.Printf("SENTRA sign-in failed: %v", err)
		if errors.As(err, &se) && (se.Status == 401 || se.Status == 403) {
			s.loginRedirect(w, r, "denied")
		} else {
			s.loginRedirect(w, r, "sentra")
		}
		return
	}
	// Anyone with a SENTRA account may reach the sign-in page; only reviewers get a session.
	if !contains(info.Permissions, permReview) && !contains(info.Roles, "admin") {
		s.audit(r.Context(), "sentra:"+info.AuthID, "signin.denied", info.Email, nil)
		s.loginRedirect(w, r, "no_access")
		return
	}
	s.startSession(w, r, info.AuthID, strings.ToLower(strings.TrimSpace(info.Email)), strings.TrimSpace(info.Name), saved.Next)
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, sentraID, email, name, next string) {
	if name == "" {
		name = email
	}
	var uid string
	err := s.db.QueryRow(r.Context(), `insert into users(sentra_id,email,name) values($1,$2,$3)
		on conflict(sentra_id) do update set email=excluded.email, name=excluded.name, last_login_at=now() returning id`, sentraID, email, name).Scan(&uid)
	if err != nil {
		log.Printf("upsert user: %v", err)
		s.loginRedirect(w, r, "server")
		return
	}
	raw := randToken(32)
	exp := time.Now().Add(time.Duration(s.cfg.SessionHours) * time.Hour)
	if _, err = s.db.Exec(r.Context(), `insert into sessions(id,user_id,expires_at) values($1,$2,$3)`, sha256hex(raw), uid, exp); err != nil {
		log.Printf("create session: %v", err)
		s.loginRedirect(w, r, "server")
		return
	}
	_, _ = s.db.Exec(r.Context(), `delete from sessions where expires_at < now()`)
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: raw, Path: "/", Expires: exp, HttpOnly: true, Secure: s.secureCookies(), SameSite: http.SameSiteLaxMode})
	s.audit(r.Context(), "user:"+email, "session.start", uid, nil)
	http.Redirect(w, r, s.cfg.AppURL+safeNext(next), http.StatusSeeOther)
}

func (s *Server) devLoginOK() bool {
	u, err := url.Parse(s.cfg.AppURL)
	return s.cfg.DevLogin && err == nil && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")
}

// authDev signs in a fixed local user. Disabled unless DEV_LOGIN=1 and APP_URL is localhost.
func (s *Server) authDev(w http.ResponseWriter, r *http.Request) {
	if !s.devLoginOK() {
		http.NotFound(w, r)
		return
	}
	s.startSession(w, r, "dev-local", "dev@localhost", "Dev reviewer", "/")
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(r) {
		fail(w, &apiErr{Status: 403, Msg: "cross-origin request refused"})
		return
	}
	if c, err := r.Cookie(sessionCookie); err == nil {
		_, _ = s.db.Exec(r.Context(), `delete from sessions where id=$1`, sha256hex(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", MaxAge: -1})
	next := "/"
	if s.cfg.SentraURL != "" {
		next = s.cfg.SentraURL + "/oauth/logout?" + url.Values{"client_id": {s.cfg.SentraClientID}, "post_logout_redirect_uri": {s.cfg.AppURL + "/"}}.Encode()
	}
	writeJSON(w, 200, map[string]string{"redirect": next})
}

func (s *Server) sessionUser(r *http.Request) *user {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return nil
	}
	var u user
	err = s.db.QueryRow(r.Context(), `select u.id,u.email,u.name from sessions x join users u on u.id=x.user_id where x.id=$1 and x.expires_at>now()`, sha256hex(c.Value)).Scan(&u.ID, &u.Email, &u.Name)
	if err != nil {
		return nil
	}
	return &u
}

// sameOrigin is the CSRF check for state-changing UI calls: browsers always send Origin on those.
func (s *Server) sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	return o == "" || o == s.cfg.AppURL
}

// ui wraps review endpoints. Agent tokens are refused here by design: only a signed-in human may review.
func (s *Server) ui(h func(http.ResponseWriter, *http.Request, *user)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			fail(w, &apiErr{Status: 403, Msg: "agent tokens cannot use review endpoints"})
			return
		}
		u := s.sessionUser(r)
		if u == nil {
			writeJSON(w, 401, map[string]any{"error": "unauthorized", "dev_login": s.devLoginOK()})
			return
		}
		if r.Method != http.MethodGet && !s.sameOrigin(r) {
			fail(w, &apiErr{Status: 403, Msg: "cross-origin request refused"})
			return
		}
		h(w, r, u)
	}
}
