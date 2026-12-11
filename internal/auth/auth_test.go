package auth

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cliff/internal/config"
	"cliff/internal/store"
	"cliff/internal/testdb"
)

type testEnvelope struct {
	Code      int             `json:"code"`
	Message   string          `json:"message"`
	Data      json.RawMessage `json:"data"`
	ErrorCode *string         `json:"errorCode"`
}

type testResponse struct {
	rec *httptest.ResponseRecorder
	env testEnvelope
}

func testConfig(t *testing.T, mutate func(*config.Config)) config.Config {
	t.Helper()
	cfg := config.FromEnv()
	cfg.TransportEncryption = false
	cfg.RegistrationOpen = false
	if mutate != nil {
		mutate(&cfg)
	}
	return cfg
}

func newTestService(t *testing.T, cfg config.Config) *Service {
	t.Helper()
	db, err := store.Open(testdb.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	svc, err := New(cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func newTestHandler(t *testing.T, cfg config.Config) (*Service, http.Handler) {
	t.Helper()
	svc := newTestService(t, cfg)
	mux := http.NewServeMux()
	svc.RegisterRoutes(mux)
	return svc, svc.Wrap(mux)
}

func call(t *testing.T, handler http.Handler, method, path string, body []byte, cookie *http.Cookie, csrf string) testResponse {
	t.Helper()
	request := httptest.NewRequest(method, path, bytes.NewReader(body))
	request.RemoteAddr = "203.0.113.7:4567"
	if cookie != nil {
		request.AddCookie(cookie)
	}
	if csrf != "" {
		request.Header.Set(csrfHeaderName, csrf)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, request)
	result := testResponse{rec: rec}
	if rec.Body.Len() > 0 && strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(rec.Body.Bytes(), &result.env); err != nil {
			t.Fatalf("%s %s 响应不是信封: %v", method, path, err)
		}
	}
	return result
}

func jsonBody(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == sessionCookieName {
			return cookie
		}
	}
	t.Fatalf("响应缺少 %s Cookie", sessionCookieName)
	return nil
}

func openCSRF(t *testing.T, handler http.Handler) (*http.Cookie, string) {
	t.Helper()
	result := call(t, handler, http.MethodGet, "/api/v1/auth/csrf", nil, nil, "")
	if result.rec.Code != http.StatusOK {
		t.Fatalf("csrf status = %d", result.rec.Code)
	}
	var data struct {
		Token      string `json:"token"`
		HeaderName string `json:"headerName"`
	}
	if err := json.Unmarshal(result.env.Data, &data); err != nil {
		t.Fatal(err)
	}
	if data.HeaderName != csrfHeaderName || data.Token == "" {
		t.Fatalf("csrf data = %+v", data)
	}
	return sessionCookie(t, result.rec), data.Token
}

func authenticatedCSRF(t *testing.T, handler http.Handler, cookie *http.Cookie) (*http.Cookie, string) {
	t.Helper()
	result := call(t, handler, http.MethodGet, "/api/v1/auth/csrf", nil, cookie, "")
	if result.rec.Code != http.StatusOK {
		t.Fatalf("csrf status = %d", result.rec.Code)
	}
	var data struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(result.env.Data, &data); err != nil {
		t.Fatal(err)
	}
	for _, refreshed := range result.rec.Result().Cookies() {
		if refreshed.Name == sessionCookieName {
			cookie = refreshed
		}
	}
	return cookie, data.Token
}

func registerUser(t *testing.T, handler http.Handler, username, password string) (*http.Cookie, string, Account) {
	t.Helper()
	cookie, csrf := openCSRF(t, handler)
	result := call(t, handler, http.MethodPost, "/api/v1/auth/register",
		jsonBody(t, map[string]string{"username": username, "password": password}), cookie, csrf)
	if result.rec.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body = %s", result.rec.Code, result.rec.Body.String())
	}
	if result.env.Code != 200 {
		t.Fatalf("register envelope code = %d", result.env.Code)
	}
	var account Account
	if err := json.Unmarshal(result.env.Data, &account); err != nil {
		t.Fatal(err)
	}
	return sessionCookie(t, result.rec), password, account
}

func TestAccountAuditFields(t *testing.T) {
	svc := newTestService(t, testConfig(t, nil))
	account, err := svc.Register(context.Background(), "audit_admin", "password123")
	if err != nil {
		t.Fatal(err)
	}
	var createdAt, updatedAt, createdBy, updatedBy string
	if err := svc.repo.db.QueryRow(`
		SELECT created_at, updated_at, COALESCE(created_by, ''), COALESCE(updated_by, '')
		FROM accounts WHERE id = $1`, account.ID).
		Scan(&createdAt, &updatedAt, &createdBy, &updatedBy); err != nil {
		t.Fatal(err)
	}
	if createdAt == "" || updatedAt != createdAt {
		t.Fatalf("账号时间审计 = %q/%q, want updated_at = created_at", createdAt, updatedAt)
	}
	if createdBy != "" || updatedBy != "" {
		t.Fatalf("账号 actor = %q/%q, want 空", createdBy, updatedBy)
	}
}

func TestRegisterLoginLogoutFlow(t *testing.T) {
	_, handler := newTestHandler(t, testConfig(t, nil))
	cookie, _, account := registerUser(t, handler, "Admin_1", "password123")
	if account.Username != "admin_1" || account.ID == "" {
		t.Fatalf("account = %+v", account)
	}
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" {
		t.Fatalf("cookie 属性不符: %+v", cookie)
	}

	me := call(t, handler, http.MethodGet, "/api/v1/auth/me", nil, cookie, "")
	if me.rec.Code != http.StatusOK {
		t.Fatalf("me status = %d", me.rec.Code)
	}
	var current Account
	if err := json.Unmarshal(me.env.Data, &current); err != nil {
		t.Fatal(err)
	}
	if current.Username != "admin_1" {
		t.Fatalf("me = %+v", current)
	}

	cookie, csrf := authenticatedCSRF(t, handler, cookie)
	logout := call(t, handler, http.MethodPost, "/api/v1/auth/logout", nil, cookie, csrf)
	if logout.rec.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d", logout.rec.Code)
	}
	if after := call(t, handler, http.MethodGet, "/api/v1/auth/me", nil, cookie, ""); after.rec.Code != http.StatusUnauthorized {
		t.Fatalf("logout 后 me status = %d", after.rec.Code)
	}

	anonCookie, anonCSRF := openCSRF(t, handler)
	login := call(t, handler, http.MethodPost, "/api/v1/auth/login",
		jsonBody(t, map[string]string{"username": "ADMIN_1", "password": "password123"}), anonCookie, anonCSRF)
	if login.rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", login.rec.Code, login.rec.Body.String())
	}
	loginCookie := sessionCookie(t, login.rec)
	if me := call(t, handler, http.MethodGet, "/api/v1/auth/me", nil, loginCookie, ""); me.rec.Code != http.StatusOK {
		t.Fatalf("login 后 me status = %d", me.rec.Code)
	}
}

func TestRegistrationGateAndDuplicateUsername(t *testing.T) {
	_, closedHandler := newTestHandler(t, testConfig(t, nil))
	registerUser(t, closedHandler, "admin", "password123")
	cookie, csrf := openCSRF(t, closedHandler)
	second := call(t, closedHandler, http.MethodPost, "/api/v1/auth/register",
		jsonBody(t, map[string]string{"username": "second", "password": "password123"}), cookie, csrf)
	if second.rec.Code != http.StatusForbidden || second.env.ErrorCode == nil || *second.env.ErrorCode != "REGISTRATION_CLOSED" {
		t.Fatalf("second register status = %d, errorCode = %v", second.rec.Code, second.env.ErrorCode)
	}

	_, openHandler := newTestHandler(t, testConfig(t, func(cfg *config.Config) { cfg.RegistrationOpen = true }))
	registerUser(t, openHandler, "first", "password123")
	registerUser(t, openHandler, "second", "password123")
	cookie, csrf = openCSRF(t, openHandler)
	duplicate := call(t, openHandler, http.MethodPost, "/api/v1/auth/register",
		jsonBody(t, map[string]string{"username": "FIRST", "password": "password123"}), cookie, csrf)
	if duplicate.rec.Code != http.StatusConflict || duplicate.env.ErrorCode == nil || *duplicate.env.ErrorCode != "USERNAME_EXISTS" {
		t.Fatalf("duplicate status = %d, errorCode = %v", duplicate.rec.Code, duplicate.env.ErrorCode)
	}
}

func TestInvalidCredentialsAndValidation(t *testing.T) {
	_, handler := newTestHandler(t, testConfig(t, func(cfg *config.Config) { cfg.RegistrationOpen = true }))
	registerUser(t, handler, "admin", "password123")

	cookie, csrf := openCSRF(t, handler)
	wrongPassword := call(t, handler, http.MethodPost, "/api/v1/auth/login",
		jsonBody(t, map[string]string{"username": "admin", "password": "wrong-password"}), cookie, csrf)
	if wrongPassword.rec.Code != http.StatusUnauthorized || wrongPassword.env.ErrorCode == nil || *wrongPassword.env.ErrorCode != "INVALID_CREDENTIALS" {
		t.Fatalf("wrong password status = %d, errorCode = %v", wrongPassword.rec.Code, wrongPassword.env.ErrorCode)
	}
	unknownUser := call(t, handler, http.MethodPost, "/api/v1/auth/login",
		jsonBody(t, map[string]string{"username": "nobody", "password": "password123"}), cookie, csrf)
	if unknownUser.rec.Code != http.StatusUnauthorized {
		t.Fatalf("unknown user status = %d", unknownUser.rec.Code)
	}

	cookie, csrf = openCSRF(t, handler)
	shortUsername := call(t, handler, http.MethodPost, "/api/v1/auth/register",
		jsonBody(t, map[string]string{"username": "ab", "password": "password123"}), cookie, csrf)
	if shortUsername.rec.Code != http.StatusBadRequest || shortUsername.env.ErrorCode == nil || *shortUsername.env.ErrorCode != "INVALID_INPUT" {
		t.Fatalf("short username status = %d, errorCode = %v", shortUsername.rec.Code, shortUsername.env.ErrorCode)
	}
	shortPassword := call(t, handler, http.MethodPost, "/api/v1/auth/register",
		jsonBody(t, map[string]string{"username": "valid_name", "password": "short"}), cookie, csrf)
	if shortPassword.rec.Code != http.StatusBadRequest {
		t.Fatalf("short password status = %d", shortPassword.rec.Code)
	}
}

func TestCSRFAndAnonymousSession(t *testing.T) {
	_, handler := newTestHandler(t, testConfig(t, func(cfg *config.Config) { cfg.RegistrationOpen = true }))

	anonCookie, anonCSRF := openCSRF(t, handler)
	if me := call(t, handler, http.MethodGet, "/api/v1/auth/me", nil, anonCookie, ""); me.rec.Code != http.StatusUnauthorized {
		t.Fatalf("匿名 me status = %d", me.rec.Code)
	}
	missingCSRF := call(t, handler, http.MethodPost, "/api/v1/auth/login",
		jsonBody(t, map[string]string{"username": "admin", "password": "password123"}), anonCookie, "")
	if missingCSRF.rec.Code != http.StatusForbidden || missingCSRF.env.ErrorCode == nil || *missingCSRF.env.ErrorCode != "CSRF_INVALID" {
		t.Fatalf("缺 CSRF status = %d, errorCode = %v", missingCSRF.rec.Code, missingCSRF.env.ErrorCode)
	}
	wrongCSRF := call(t, handler, http.MethodPost, "/api/v1/auth/login",
		jsonBody(t, map[string]string{"username": "admin", "password": "password123"}), anonCookie, anonCSRF+"x")
	if wrongCSRF.rec.Code != http.StatusForbidden {
		t.Fatalf("错 CSRF status = %d", wrongCSRF.rec.Code)
	}
	noSessionLogin := call(t, handler, http.MethodPost, "/api/v1/auth/login",
		jsonBody(t, map[string]string{"username": "admin", "password": "password123"}), nil, "token")
	if noSessionLogin.rec.Code != http.StatusForbidden {
		t.Fatalf("无会话 login status = %d", noSessionLogin.rec.Code)
	}
}

func TestLoginRateLimit(t *testing.T) {
	_, handler := newTestHandler(t, testConfig(t, func(cfg *config.Config) {
		cfg.RegistrationOpen = true
		cfg.AuthAttemptsPerWindow = 3
	}))
	registerUser(t, handler, "admin", "password123")
	cookie, csrf := openCSRF(t, handler)
	for attempt := 0; attempt < 2; attempt++ {
		result := call(t, handler, http.MethodPost, "/api/v1/auth/login",
			jsonBody(t, map[string]string{"username": "admin", "password": "wrong-password"}), cookie, csrf)
		if result.rec.Code != http.StatusUnauthorized {
			t.Fatalf("第 %d 次尝试 status = %d", attempt+1, result.rec.Code)
		}
	}
	limited := call(t, handler, http.MethodPost, "/api/v1/auth/login",
		jsonBody(t, map[string]string{"username": "admin", "password": "password123"}), cookie, csrf)
	if limited.rec.Code != http.StatusTooManyRequests || limited.env.ErrorCode == nil || *limited.env.ErrorCode != "RATE_LIMITED" {
		t.Fatalf("限流 status = %d, errorCode = %v", limited.rec.Code, limited.env.ErrorCode)
	}
	if limited.rec.Header().Get("Retry-After") != "600" {
		t.Fatalf("Retry-After = %q", limited.rec.Header().Get("Retry-After"))
	}
}

func TestTransportEncryption(t *testing.T) {
	_, handler := newTestHandler(t, testConfig(t, func(cfg *config.Config) { cfg.TransportEncryption = true }))

	params := call(t, handler, http.MethodGet, "/api/v1/crypto/params", nil, nil, "")
	if params.rec.Code != http.StatusOK {
		t.Fatalf("params status = %d", params.rec.Code)
	}
	var cryptoParams struct {
		Enabled   bool   `json:"enabled"`
		Algorithm string `json:"algorithm"`
		PublicKey string `json:"publicKey"`
	}
	if err := json.Unmarshal(params.env.Data, &cryptoParams); err != nil {
		t.Fatal(err)
	}
	if !cryptoParams.Enabled || cryptoParams.Algorithm != transportAlgorithm || cryptoParams.PublicKey == "" {
		t.Fatalf("params = %+v", cryptoParams)
	}

	cookie, csrf := openCSRF(t, handler)
	payload := jsonBody(t, map[string]string{"username": "enc_admin", "password": "password123"})
	encrypted := encryptForTest(t, cryptoParams.PublicKey, "POST /api/v1/auth/register", payload)
	register := call(t, handler, http.MethodPost, "/api/v1/auth/register", encrypted, cookie, csrf)
	if register.rec.Code != http.StatusCreated {
		t.Fatalf("加密注册 status = %d, body = %s", register.rec.Code, register.rec.Body.String())
	}

	malformed := call(t, handler, http.MethodPost, "/api/v1/auth/register", []byte(`{"v":2}`), cookie, csrf)
	if malformed.rec.Code != http.StatusBadRequest || malformed.env.ErrorCode == nil || *malformed.env.ErrorCode != "CRYPTO_REQUIRED" {
		t.Fatalf("畸形信封 status = %d, errorCode = %v", malformed.rec.Code, malformed.env.ErrorCode)
	}

	wrongAAD := encryptForTest(t, cryptoParams.PublicKey, "POST /api/v1/auth/login", payload)
	invalid := call(t, handler, http.MethodPost, "/api/v1/auth/register", wrongAAD, cookie, csrf)
	if invalid.rec.Code != http.StatusBadRequest || invalid.env.ErrorCode == nil || *invalid.env.ErrorCode != "CRYPTO_INVALID" {
		t.Fatalf("AAD 不符 status = %d, errorCode = %v", invalid.rec.Code, invalid.env.ErrorCode)
	}
}

func TestExpiredSessionRejected(t *testing.T) {
	svc := newTestService(t, testConfig(t, nil))
	account, err := svc.Register(context.Background(), "admin", "password123")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := svc.repo.insertSession(context.Background(), "expired-session", &account.ID, "csrf",
		now.Add(-2*time.Hour), now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.RegisterRoutes(mux)
	handler := svc.Wrap(mux)
	result := call(t, handler, http.MethodGet, "/api/v1/auth/me", nil,
		&http.Cookie{Name: sessionCookieName, Value: "expired-session"}, "")
	if result.rec.Code != http.StatusUnauthorized {
		t.Fatalf("过期会话 me status = %d", result.rec.Code)
	}
	if _, found, err := svc.repo.findSession(context.Background(), "expired-session"); err != nil || found {
		t.Fatalf("过期会话应被删除, found = %v, err = %v", found, err)
	}
}

func encryptForTest(t *testing.T, publicKeyBase64, aad string, plain []byte) []byte {
	t.Helper()
	serverKeyBytes, err := base64.StdEncoding.DecodeString(publicKeyBase64)
	if err != nil {
		t.Fatal(err)
	}
	serverKey, err := ecdh.X25519().NewPublicKey(serverKeyBytes)
	if err != nil {
		t.Fatal(err)
	}
	clientKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := clientKey.ECDH(serverKey)
	if err != nil {
		t.Fatal(err)
	}
	key := hkdfSHA256(shared, make([]byte, transportSaltBytes), []byte(transportInfo), transportKeyBytes)
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	iv := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(iv); err != nil {
		t.Fatal(err)
	}
	ciphertext := gcm.Seal(nil, iv, plain, []byte(aad))
	envelope := transportEnvelope{
		V:   2,
		EPK: base64.StdEncoding.EncodeToString(clientKey.PublicKey().Bytes()),
		IV:  base64.StdEncoding.EncodeToString(iv),
		CT:  base64.StdEncoding.EncodeToString(ciphertext),
	}
	raw, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
