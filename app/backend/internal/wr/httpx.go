package wr

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"

	"github.com/jackc/pgx/v5"
)

type apiErr struct {
	Status int
	Msg    string
	Extra  map[string]any
}

func (e *apiErr) Error() string { return e.Msg }

func bad(msg string) *apiErr { return &apiErr{Status: 400, Msg: msg} }

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		log.Printf("marshal: %v", err)
		status, b = 500, []byte(`{"error":"internal error"}`)
	}
	writeRaw(w, status, b)
}

func writeRaw(w http.ResponseWriter, status int, b []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

// fail maps an error to a JSON response. Unknown errors are logged and hidden from the client.
func fail(w http.ResponseWriter, err error) {
	var ae *apiErr
	switch {
	case errors.As(err, &ae):
		body := map[string]any{"error": ae.Msg}
		for k, v := range ae.Extra {
			body[k] = v
		}
		writeJSON(w, ae.Status, body)
	case errors.Is(err, pgx.ErrNoRows):
		writeJSON(w, 404, map[string]any{"error": "not found"})
	default:
		log.Printf("internal error: %v", err)
		writeJSON(w, 500, map[string]any{"error": "internal error"})
	}
}

// readJSON is strict: unknown fields are rejected so an agent typo is not silently dropped.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		fail(w, bad("invalid JSON body: "+err.Error()))
		return false
	}
	return true
}

func randToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func sha256hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func readFile(p string) (string, error) {
	b, err := os.ReadFile(p)
	return string(b), err
}
