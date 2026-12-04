package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type inspirationDTO struct {
	ID        string   `json:"id"`
	Content   string   `json:"content"`
	Tags      []string `json:"tags"`
	CreatedAt string   `json:"createdAt"`
	UpdatedAt string   `json:"updatedAt"`
}

func TestInspirationHTTPRequiresLogin(t *testing.T) {
	s := newTestServer(t)
	rec, env := do(t, s, "GET", "/api/v1/inspirations")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if env.ErrorCode == nil || *env.ErrorCode != "UNAUTHENTICATED" {
		t.Fatalf("errorCode = %v", env.ErrorCode)
	}
}

func TestInspirationHTTPRequiresCSRF(t *testing.T) {
	s := newTestServer(t)
	client := newAPIClient(t, s, "alice")
	request := httptest.NewRequest("POST", "/api/v1/inspirations",
		strings.NewReader(`{"content":"正文"}`))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(client.cookie)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, request)
	var env envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusForbidden || env.ErrorCode == nil || *env.ErrorCode != "CSRF_INVALID" {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestInspirationHTTPCRUD(t *testing.T) {
	s := newTestServer(t)
	alice := newAPIClient(t, s, "alice")
	bob := newAPIClient(t, s, "bob")

	rec, env := alice.do(t, http.MethodGet, "/api/v1/inspirations", nil, "")
	if rec.Code != http.StatusOK || string(env.Data) != "[]" {
		t.Fatalf("初始列表 status = %d, data = %s", rec.Code, env.Data)
	}

	rec, env = alice.do(t, http.MethodPost, "/api/v1/inspirations",
		strings.NewReader(`{"content":"  一个画面  ","tags":["人物"," 人物 ",""]}`), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("创建 status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var created inspirationDTO
	if err := json.Unmarshal(env.Data, &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Content != "一个画面" ||
		len(created.Tags) != 1 || created.Tags[0] != "人物" {
		t.Fatalf("created = %+v", created)
	}
	if created.CreatedAt == "" || created.UpdatedAt == "" {
		t.Fatalf("时间戳缺失: %+v", created)
	}

	rec, env = alice.do(t, http.MethodGet, "/api/v1/inspirations", nil, "")
	var listed []inspirationDTO
	if err := json.Unmarshal(env.Data, &listed); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || len(listed) != 1 || listed[0].ID != created.ID {
		t.Fatalf("列表 status = %d, data = %s", rec.Code, env.Data)
	}

	rec, env = bob.do(t, http.MethodGet, "/api/v1/inspirations", nil, "")
	if rec.Code != http.StatusOK || string(env.Data) != "[]" {
		t.Fatalf("他人列表 status = %d, data = %s", rec.Code, env.Data)
	}
	rec, env = bob.do(t, http.MethodPut, "/api/v1/inspirations/"+created.ID,
		strings.NewReader(`{"content":"越权","tags":[]}`), "application/json")
	if rec.Code != http.StatusForbidden || env.ErrorCode == nil || *env.ErrorCode != "FORBIDDEN" {
		t.Fatalf("越权更新 status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec, env = bob.do(t, http.MethodDelete, "/api/v1/inspirations/"+created.ID, nil, "")
	if rec.Code != http.StatusForbidden || env.ErrorCode == nil || *env.ErrorCode != "FORBIDDEN" {
		t.Fatalf("越权删除 status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec, env = bob.do(t, http.MethodPut, "/api/v1/inspirations/missing",
		strings.NewReader(`{"content":"正文","tags":[]}`), "application/json")
	if rec.Code != http.StatusNotFound || env.ErrorCode == nil || *env.ErrorCode != "NOT_FOUND" {
		t.Fatalf("更新不存在 status = %d, body = %s", rec.Code, rec.Body.String())
	}

	rec, env = alice.do(t, http.MethodPut, "/api/v1/inspirations/"+created.ID,
		strings.NewReader(`{"content":"改过的正文","tags":["结构"]}`), "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("更新 status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var updated inspirationDTO
	if err := json.Unmarshal(env.Data, &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Content != "改过的正文" || len(updated.Tags) != 1 || updated.Tags[0] != "结构" ||
		updated.CreatedAt != created.CreatedAt {
		t.Fatalf("updated = %+v", updated)
	}

	rec, env = alice.do(t, http.MethodPost, "/api/v1/inspirations",
		strings.NewReader(`{"content":"   ","tags":[]}`), "application/json")
	if rec.Code != http.StatusBadRequest || env.ErrorCode == nil || *env.ErrorCode != "INVALID_INPUT" {
		t.Fatalf("空正文 status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec, env = alice.do(t, http.MethodPost, "/api/v1/inspirations",
		strings.NewReader(`{"content":"正文","tags":["1","2","3","4","5","6","7","8","9"]}`), "application/json")
	if rec.Code != http.StatusBadRequest || env.ErrorCode == nil || *env.ErrorCode != "INVALID_INPUT" {
		t.Fatalf("标签过多 status = %d, body = %s", rec.Code, rec.Body.String())
	}

	rec, _ = alice.do(t, http.MethodDelete, "/api/v1/inspirations/"+created.ID, nil, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("删除 status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec, env = alice.do(t, http.MethodGet, "/api/v1/inspirations", nil, "")
	if rec.Code != http.StatusOK || string(env.Data) != "[]" {
		t.Fatalf("删除后列表 status = %d, data = %s", rec.Code, env.Data)
	}
	rec, env = alice.do(t, http.MethodDelete, "/api/v1/inspirations/"+created.ID, nil, "")
	if rec.Code != http.StatusNotFound || env.ErrorCode == nil || *env.ErrorCode != "NOT_FOUND" {
		t.Fatalf("重复删除 status = %d, body = %s", rec.Code, rec.Body.String())
	}
}
