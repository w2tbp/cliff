package server

import (
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"cliff/internal/appdir"
	"cliff/internal/config"
	"cliff/internal/store"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	dirs, err := appdir.Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	cfg := config.FromEnv()
	cfg.TransportEncryption = false
	cfg.RegistrationOpen = true
	s, err := New(cfg, dirs, db, log.New(httptest.NewRecorder(), "", 0), "test-version")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type envelope struct {
	Code      int             `json:"code"`
	Message   string          `json:"message"`
	Data      json.RawMessage `json:"data"`
	ErrorCode *string         `json:"errorCode"`
	Timestamp string          `json:"timestamp"`
}

func do(t *testing.T, s *Server, method, target string) (*httptest.ResponseRecorder, envelope) {
	t.Helper()
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	var env envelope
	if rec.Body.Len() > 0 && strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("%s %s 响应不是信封: %v", method, target, err)
		}
	}
	return rec, env
}

func TestHealth(t *testing.T) {
	s := newTestServer(t)
	rec, env := do(t, s, "GET", "/api/v1/health")
	if rec.Code != http.StatusOK || env.Code != 200 {
		t.Fatalf("status=%d env.Code=%d", rec.Code, env.Code)
	}
	if !strings.Contains(string(env.Data), `"status":"UP"`) {
		t.Fatalf("data = %s", env.Data)
	}
	if !strings.Contains(string(env.Data), `"version":"test-version"`) {
		t.Fatalf("data = %s", env.Data)
	}
	if env.ErrorCode != nil {
		t.Fatalf("errorCode 应为 null, got %v", *env.ErrorCode)
	}
}

func TestUnknownAPIRequiresLogin(t *testing.T) {
	s := newTestServer(t)
	rec, env := do(t, s, "GET", "/api/v1/nope")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
	if env.ErrorCode == nil || *env.ErrorCode != "UNAUTHENTICATED" {
		t.Fatalf("errorCode = %v", env.ErrorCode)
	}
}

func TestSPAFallbackServesIndex(t *testing.T) {
	s := newTestServer(t)
	for _, target := range []string{"/", "/login", "/books/abc-123"} {
		rec, _ := do(t, s, "GET", target)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d", target, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "<html") {
			t.Fatalf("%s 未返回 index.html", target)
		}
	}
}

func TestAPIPostNeedsCSRF(t *testing.T) {
	s := newTestServer(t)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/health", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	var env envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.ErrorCode == nil || *env.ErrorCode != "CSRF_INVALID" {
		t.Fatalf("errorCode = %v", env.ErrorCode)
	}
}
