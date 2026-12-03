package auth

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cliff/internal/httpx"
)

const (
	sessionCookieName     = "CLIFF_SESSION"
	csrfHeaderName        = "X-CSRF-TOKEN"
	contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"
)

type contextKey int

const (
	sessionContextKey contextKey = iota
	accountContextKey
)

func SessionFromContext(ctx context.Context) (sessionRow, bool) {
	session, ok := ctx.Value(sessionContextKey).(sessionRow)
	return session, ok
}

func AccountFromContext(ctx context.Context) (Account, bool) {
	account, ok := ctx.Value(accountContextKey).(Account)
	return account, ok
}

func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/auth/status", s.handleStatus)
	mux.HandleFunc("GET /api/v1/auth/csrf", s.handleCSRF)
	mux.HandleFunc("POST /api/v1/auth/register", s.handleRegister)
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("GET /api/v1/auth/me", s.handleMe)
	mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/v1/crypto/params", s.handleCryptoParams)
}

// Wrap 负责安全响应头、体积限制、登录限流、传输解密、会话加载、CSRF 与登录态校验。
func (s *Service) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setSecurityHeaders(w)
		if !s.enforceBodyLimit(w, r) {
			return
		}
		if !s.enforceRateLimit(w, r) {
			return
		}
		if s.crypto.Enabled() && isEncryptedRequest(r) && !s.decryptRequest(w, r) {
			return
		}

		ctx := r.Context()
		var session sessionRow
		hasSession := false
		if cookie, err := r.Cookie(sessionCookieName); err == nil && cookie.Value != "" {
			found, ok, err := s.Session(ctx, cookie.Value)
			if err != nil {
				httpx.WriteError(w, err)
				return
			}
			if ok {
				session, hasSession = found, true
				ctx = context.WithValue(ctx, sessionContextKey, session)
				if session.AccountID != nil {
					ctx = context.WithValue(ctx, accountContextKey, Account{
						ID: *session.AccountID, Username: session.Username,
					})
				}
			}
		}
		r = r.WithContext(ctx)

		if isAPIPath(r.URL.Path) && isMutatingMethod(r.Method) {
			supplied := r.Header.Get(csrfHeaderName)
			if !hasSession || subtle.ConstantTimeCompare([]byte(supplied), []byte(session.CSRFToken)) != 1 {
				httpx.Fail(w, http.StatusForbidden, "CSRF_INVALID", "安全令牌已过期，请刷新后重试")
				return
			}
		}
		if isAPIPath(r.URL.Path) && !isPublicRequest(r) {
			if !hasSession || session.AccountID == nil {
				httpx.Fail(w, http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Service) handleStatus(w http.ResponseWriter, r *http.Request) {
	allowed, err := s.RegistrationAllowed(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, map[string]bool{"registrationAllowed": allowed})
}

func (s *Service) handleCSRF(w http.ResponseWriter, r *http.Request) {
	session, ok := SessionFromContext(r.Context())
	if !ok {
		var err error
		session, err = s.CreateSession(r.Context(), nil)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		s.setSessionCookie(w, session)
	}
	httpx.OK(w, map[string]string{"token": session.CSRFToken, "headerName": csrfHeaderName})
}

func (s *Service) handleRegister(w http.ResponseWriter, r *http.Request) {
	var credentials struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &credentials); err != nil {
		httpx.WriteError(w, err)
		return
	}
	account, err := s.Register(r.Context(), credentials.Username, credentials.Password)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := s.signIn(w, r, account); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.Created(w, account)
}

func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) {
	var credentials struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &credentials); err != nil {
		httpx.WriteError(w, err)
		return
	}
	account, err := s.Authenticate(r.Context(), credentials.Username, credentials.Password)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := s.signIn(w, r, account); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, account)
}

func (s *Service) handleMe(w http.ResponseWriter, r *http.Request) {
	account, ok := AccountFromContext(r.Context())
	if !ok {
		httpx.Fail(w, http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录")
		return
	}
	httpx.OK(w, account)
}

func (s *Service) handleLogout(w http.ResponseWriter, r *http.Request) {
	if session, ok := SessionFromContext(r.Context()); ok {
		if err := s.DestroySession(r.Context(), session.ID); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	s.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) handleCryptoParams(w http.ResponseWriter, r *http.Request) {
	if !s.crypto.Enabled() {
		httpx.OK(w, map[string]any{"enabled": false, "algorithm": nil, "publicKey": nil})
		return
	}
	httpx.OK(w, map[string]any{
		"enabled":   true,
		"algorithm": transportAlgorithm,
		"publicKey": s.crypto.PublicKey(),
	})
}

func (s *Service) signIn(w http.ResponseWriter, r *http.Request, account Account) error {
	if previous, ok := SessionFromContext(r.Context()); ok {
		if err := s.DestroySession(r.Context(), previous.ID); err != nil {
			return err
		}
	}
	session, err := s.CreateSession(r.Context(), &account.ID)
	if err != nil {
		return err
	}
	s.setSessionCookie(w, session)
	return nil
}

func (s *Service) setSessionCookie(w http.ResponseWriter, session sessionRow) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    session.ID,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(s.cfg.SessionTTL.Seconds()),
	})
}

func (s *Service) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
	})
}

func (s *Service) enforceBodyLimit(w http.ResponseWriter, r *http.Request) bool {
	limit := int64(16 << 10)
	if isEncryptedRequest(r) {
		limit = 64 << 10
	}
	if r.Method == http.MethodPost && strings.HasSuffix(strings.TrimSuffix(r.URL.Path, "/"), "/import") {
		limit = 21 << 20
	}
	if r.ContentLength > limit {
		httpx.Fail(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "请求内容过大")
		return false
	}
	if r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, limit)
	}
	return true
}

func (s *Service) enforceRateLimit(w http.ResponseWriter, r *http.Request) bool {
	key, limit := "", 0
	switch {
	case r.Method == http.MethodPost && samePath(r.URL.Path, "/api/v1/auth/login"),
		r.Method == http.MethodPost && samePath(r.URL.Path, "/api/v1/auth/register"):
		key, limit = "auth:"+remoteIP(r), s.cfg.AuthAttemptsPerWindow
	case r.Method == http.MethodGet && samePath(r.URL.Path, "/api/v1/auth/csrf"):
		key, limit = "csrf:"+remoteIP(r), max(60, s.cfg.AuthAttemptsPerWindow*4)
	default:
		return true
	}
	if limit <= 0 {
		limit = 10
	}
	if allowed, _ := s.limiter.allow(key, limit); !allowed {
		w.Header().Set("Retry-After", "600")
		httpx.Fail(w, http.StatusTooManyRequests, "RATE_LIMITED", "尝试过于频繁，请十分钟后再试")
		return false
	}
	return true
}

func (s *Service) decryptRequest(w http.ResponseWriter, r *http.Request) bool {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			httpx.Fail(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "请求内容过大")
		} else {
			httpx.Fail(w, http.StatusBadRequest, "CRYPTO_REQUIRED", "请求必须使用传输加密，请刷新页面后重试")
		}
		return false
	}
	envelope, ok := parseEnvelope(raw)
	if !ok {
		httpx.Fail(w, http.StatusBadRequest, "CRYPTO_REQUIRED", "请求必须使用传输加密，请刷新页面后重试")
		return false
	}
	aad := []byte(r.Method + " " + r.URL.RequestURI())
	plain, err := s.crypto.decrypt(envelope.EPK, envelope.IV, envelope.CT, aad)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, "CRYPTO_INVALID", "无法解密请求内容，请刷新页面后重试")
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(plain))
	r.ContentLength = int64(len(plain))
	r.Header.Set("Content-Length", strconv.Itoa(len(plain)))
	return true
}

func decodeJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			return httpx.New(http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "请求内容过大")
		}
		return httpx.BadRequest("INVALID_INPUT", "请求格式不正确")
	}
	return nil
}

func setSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
}

func isAPIPath(path string) bool {
	return strings.HasPrefix(path, "/api/")
}

func isMutatingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

func isEncryptedRequest(r *http.Request) bool {
	path := strings.TrimSuffix(r.URL.Path, "/")
	switch {
	case r.Method == http.MethodPost && (path == "/api/v1/auth/login" || path == "/api/v1/auth/register"):
		return true
	case r.Method == http.MethodPut && path == "/api/v1/ai/settings":
		return true
	}
	return false
}

func isPublicRequest(r *http.Request) bool {
	switch r.Method + " " + strings.TrimSuffix(r.URL.Path, "/") {
	case "GET /api/v1/health",
		"GET /api/v1/crypto/params",
		"GET /api/v1/auth/status",
		"GET /api/v1/auth/csrf",
		"POST /api/v1/auth/login",
		"POST /api/v1/auth/register":
		return true
	}
	return false
}

func samePath(actual, expected string) bool {
	return strings.TrimSuffix(actual, "/") == expected
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
