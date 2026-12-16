package api

import (
	"context"
	"crypto/subtle"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/chumichev/school-rewards/internal/app"
)

const cookieName = "sr_session"

type ctxKey int

const userKey ctxKey = 1

type authedHandler func(w http.ResponseWriter, r *http.Request, u *app.User)

func (s *Server) secureRequest(r *http.Request) bool {
	if r.TLS != nil || strings.HasPrefix(s.PublicURL, "https://") {
		return true
	}
	return s.TrustProxy && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, sess *app.Session) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: sess.Token, Path: "/", Expires: sess.ExpiresAt,
		HttpOnly: true, Secure: s.secureRequest(r), SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, Expires: time.Unix(0, 0),
		HttpOnly: true, Secure: s.secureRequest(r), SameSite: http.SameSiteLaxMode})
}

func unsafeMethod(m string) bool {
	return m != http.MethodGet && m != http.MethodHead && m != http.MethodOptions
}

// sameOrigin rejects cross-site requests that carry an Origin header from elsewhere.
func (s *Server) sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" || o == "null" {
		// Browsers always send Origin on cross-site POSTs; its absence means same-origin or a non-browser client.
		return o == ""
	}
	u, err := url.Parse(o)
	if err != nil {
		return false
	}
	host := r.Host
	if s.TrustProxy && r.Header.Get("X-Forwarded-Host") != "" {
		host = r.Header.Get("X-Forwarded-Host")
	}
	if strings.EqualFold(u.Host, host) {
		return true
	}
	if s.PublicURL != "" {
		if p, err := url.Parse(s.PublicURL); err == nil && strings.EqualFold(p.Host, u.Host) {
			return true
		}
	}
	return false
}

// public wraps unauthenticated endpoints that change state (login, setup, invite).
func (s *Server) public(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if unsafeMethod(r.Method) && !s.sameOrigin(r) {
			writeErr(w, http.StatusForbidden, "bad_origin", "Запрос с чужого сайта отклонён")
			return
		}
		h(w, r)
	}
}

// auth resolves the session and enforces CSRF on state-changing requests:
// the X-CSRF-Token header must equal the session's token (ТЗ §9).
func (s *Server) auth(h authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "unauthorized", "Нужно войти")
			return
		}
		u, sess, err := s.App.SessionUser(r.Context(), c.Value)
		if err != nil {
			fail(w, r, err)
			return
		}
		if u == nil {
			s.clearSessionCookie(w, r)
			writeErr(w, http.StatusUnauthorized, "unauthorized", "Сессия истекла, войдите снова")
			return
		}
		if sess.Renewed {
			s.setSessionCookie(w, r, sess)
		}
		if unsafeMethod(r.Method) {
			tok := r.Header.Get("X-CSRF-Token")
			if !s.sameOrigin(r) || tok == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(sess.CSRF)) != 1 {
				writeErr(w, http.StatusForbidden, "csrf", "Отсутствует или неверный CSRF-токен")
				return
			}
		}
		h(w, r.WithContext(context.WithValue(r.Context(), userKey, u)), u)
	}
}

func (s *Server) baseURL(r *http.Request) string {
	if s.PublicURL != "" {
		return s.PublicURL
	}
	scheme := "http"
	if s.secureRequest(r) {
		scheme = "https"
	}
	host := r.Host
	if s.TrustProxy && r.Header.Get("X-Forwarded-Host") != "" {
		host = r.Header.Get("X-Forwarded-Host")
	}
	return scheme + "://" + host
}

type meResponse struct {
	User *app.User `json:"user"`
	CSRF string    `json:"csrf_token"`
}

func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	need, err := s.App.NeedsSetup(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"needs_setup": need, "suggested_year": app.DefaultYearFor(s.App.Clock.Today())})
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.allow("setup:"+clientIP(r, s.TrustProxy), 5, 1) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "Слишком много попыток, подождите минуту")
		return
	}
	var in app.SetupInput
	if !decode(w, r, &in) {
		return
	}
	u, sess, err := s.App.Setup(r.Context(), in, r.UserAgent())
	if err != nil {
		fail(w, r, err)
		return
	}
	s.setSessionCookie(w, r, sess)
	writeJSON(w, http.StatusCreated, meResponse{User: u, CSRF: sess.CSRF})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.allow("login:"+clientIP(r, s.TrustProxy), 10, 5) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "Слишком много попыток входа, подождите минуту")
		return
	}
	var in struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	u, sess, err := s.App.Login(r.Context(), in.Login, in.Password, r.UserAgent())
	if err != nil {
		fail(w, r, err)
		return
	}
	s.setSessionCookie(w, r, sess)
	writeJSON(w, http.StatusOK, meResponse{User: u, CSRF: sess.CSRF})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request, u *app.User) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.App.Logout(r.Context(), c.Value)
	}
	s.clearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request, u *app.User) {
	c, _ := r.Cookie(cookieName)
	_, sess, err := s.App.SessionUser(r.Context(), c.Value)
	if err != nil || sess == nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, meResponse{User: u, CSRF: sess.CSRF})
}

func (s *Server) handleUpdateMe(w http.ResponseWriter, r *http.Request, u *app.User) {
	var p app.ProfilePatch
	if !decode(w, r, &p) {
		return
	}
	nu, err := s.App.UpdateProfile(r.Context(), u, p)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, nu)
}

func (s *Server) handleInviteInfo(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.allow("token:"+clientIP(r, s.TrustProxy), 20, 10) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "Слишком много запросов")
		return
	}
	inv, err := s.App.InviteByToken(r.Context(), r.PathValue("token"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": inv.Name, "email": inv.Email, "role": inv.Role, "expires_at": inv.ExpiresAt})
}

func (s *Server) handleAcceptInvite(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.allow("token:"+clientIP(r, s.TrustProxy), 20, 10) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "Слишком много запросов")
		return
	}
	var in struct {
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	u, sess, err := s.App.AcceptInvite(r.Context(), r.PathValue("token"), in.Password, r.UserAgent())
	if err != nil {
		fail(w, r, err)
		return
	}
	s.setSessionCookie(w, r, sess)
	writeJSON(w, http.StatusCreated, meResponse{User: u, CSRF: sess.CSRF})
}

func (s *Server) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.allow("token:"+clientIP(r, s.TrustProxy), 20, 10) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "Слишком много запросов")
		return
	}
	var in struct {
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	u, sess, err := s.App.ResetPassword(r.Context(), r.PathValue("token"), in.Password, r.UserAgent())
	if err != nil {
		fail(w, r, err)
		return
	}
	s.setSessionCookie(w, r, sess)
	writeJSON(w, http.StatusOK, meResponse{User: u, CSRF: sess.CSRF})
}
