package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

const (
	sessionCookieName = "gvr_session"
	sessionLifetime   = 30 * 24 * time.Hour
)

type sessionPayload struct {
	Username string `json:"u"`
	Expires  int64  `json:"exp"`
}

type sessionManager struct {
	secret []byte
}

func newSessionManager(secret string) *sessionManager {
	return &sessionManager{secret: []byte(secret)}
}

func (m *sessionManager) sign(payload []byte) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write(payload)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (m *sessionManager) issue(username string, now time.Time) string {
	payload, _ := json.Marshal(sessionPayload{
		Username: username,
		Expires:  now.Add(sessionLifetime).Unix(),
	})
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	return encoded + "." + m.sign([]byte(encoded))
}

func (m *sessionManager) parse(value string, now time.Time) (string, bool) {
	encoded, sig, ok := strings.Cut(value, ".")
	if !ok || encoded == "" || sig == "" {
		return "", false
	}
	expected := m.sign([]byte(encoded))
	if !hmac.Equal([]byte(sig), []byte(expected)) {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", false
	}
	var payload sessionPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", false
	}
	if payload.Username == "" || now.Unix() >= payload.Expires {
		return "", false
	}
	return payload.Username, true
}

func isSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	proto := firstHeaderValue(r.Header.Get("X-Forwarded-Proto"))
	return strings.EqualFold(proto, "https")
}

func firstHeaderValue(v string) string {
	if i := strings.IndexByte(v, ','); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, username string) {
	now := s.now()
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    s.session.issue(username, now),
		Path:     "/",
		MaxAge:   int(sessionLifetime.Seconds()),
		Expires:  now.Add(sessionLifetime),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isSecureRequest(r),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isSecureRequest(r),
	})
}

func (s *Server) currentUser(r *http.Request) (string, bool) {
	if !s.store.AuthRequired() {
		return "", true
	}
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return "", false
	}
	return s.session.parse(c.Value, s.now())
}

func (s *Server) isLoggedIn(r *http.Request) bool {
	_, ok := s.currentUser(r)
	return ok
}
