package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type trinovelFragmentDTO struct {
	ID      string `json:"id"`
	Content string `json:"content"`
}

type trinovelNovelDTO struct {
	ID          string               `json:"id"`
	Protagonist string               `json:"protagonist"`
	Words       []string             `json:"words"`
	Fragment    *trinovelFragmentDTO `json:"fragment"`
	Content     string               `json:"content"`
	CreatedAt   string               `json:"createdAt"`
	UpdatedAt   string               `json:"updatedAt"`
}

func TestTrinovelHTTPRequiresLogin(t *testing.T) {
	s := newTestServer(t)
	for _, target := range []string{"/api/v1/trinovel/novels"} {
		rec, env := do(t, s, "GET", target)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s status = %d", target, rec.Code)
		}
		if env.ErrorCode == nil || *env.ErrorCode != "UNAUTHENTICATED" {
			t.Fatalf("%s errorCode = %v", target, env.ErrorCode)
		}
	}
}

func TestTrinovelHTTPRequiresCSRF(t *testing.T) {
	s := newTestServer(t)
	client := newAPIClient(t, s, "alice")
	request := httptest.NewRequest("POST", "/api/v1/trinovel/ideas", nil)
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

func TestTrinovelDrawWithoutModelKey(t *testing.T) {
	s := newTestServer(t)
	alice := newAPIClient(t, s, "alice")
	rec, env := alice.do(t, http.MethodPost, "/api/v1/trinovel/ideas", nil, "")
	if rec.Code != http.StatusBadRequest || env.ErrorCode == nil || *env.ErrorCode != "NO_MODEL_KEY" {
		t.Fatalf("未配置模型 status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestTrinovelHTTPCRUD(t *testing.T) {
	s := newTestServer(t)
	alice := newAPIClient(t, s, "alice")
	bob := newAPIClient(t, s, "bob")

	rec, env := alice.do(t, http.MethodGet, "/api/v1/trinovel/novels", nil, "")
	if rec.Code != http.StatusOK || string(env.Data) != "[]" {
		t.Fatalf("初始列表 status = %d, data = %s", rec.Code, env.Data)
	}

	body := `{"protagonist":"沈晚舟","words":["铜镜","梅雨","退潮"],` +
		`"fragment":{"id":"frag-1","content":"雨夜，旧车站。"},` +
		`"content":"沈晚舟在梅雨里擦亮铜镜，屋外正在退潮。"}`
	rec, env = alice.do(t, http.MethodPost, "/api/v1/trinovel/novels", strings.NewReader(body), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("创建 status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var created trinovelNovelDTO
	if err := json.Unmarshal(env.Data, &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Protagonist != "沈晚舟" || len(created.Words) != 3 ||
		created.Fragment == nil || created.Fragment.ID != "frag-1" || created.CreatedAt == "" {
		t.Fatalf("created = %+v", created)
	}

	rec, env = alice.do(t, http.MethodGet, "/api/v1/trinovel/novels", nil, "")
	var listed []trinovelNovelDTO
	if err := json.Unmarshal(env.Data, &listed); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || len(listed) != 1 || listed[0].ID != created.ID {
		t.Fatalf("列表 status = %d, data = %s", rec.Code, env.Data)
	}

	rec, env = bob.do(t, http.MethodGet, "/api/v1/trinovel/novels", nil, "")
	if rec.Code != http.StatusOK || string(env.Data) != "[]" {
		t.Fatalf("他人列表 status = %d, data = %s", rec.Code, env.Data)
	}
	rec, env = bob.do(t, http.MethodPut, "/api/v1/trinovel/novels/"+created.ID,
		strings.NewReader(`{"content":"越权"}`), "application/json")
	if rec.Code != http.StatusForbidden || env.ErrorCode == nil || *env.ErrorCode != "FORBIDDEN" {
		t.Fatalf("越权更新 status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec, env = bob.do(t, http.MethodDelete, "/api/v1/trinovel/novels/"+created.ID, nil, "")
	if rec.Code != http.StatusForbidden || env.ErrorCode == nil || *env.ErrorCode != "FORBIDDEN" {
		t.Fatalf("越权删除 status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec, env = bob.do(t, http.MethodPut, "/api/v1/trinovel/novels/missing",
		strings.NewReader(`{"content":"正文"}`), "application/json")
	if rec.Code != http.StatusNotFound || env.ErrorCode == nil || *env.ErrorCode != "NOT_FOUND" {
		t.Fatalf("更新不存在 status = %d, body = %s", rec.Code, rec.Body.String())
	}

	rec, env = alice.do(t, http.MethodPut, "/api/v1/trinovel/novels/"+created.ID,
		strings.NewReader(`{"content":"改过的正文"}`), "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("更新 status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var updated trinovelNovelDTO
	if err := json.Unmarshal(env.Data, &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Content != "改过的正文" || updated.Protagonist != created.Protagonist ||
		updated.Fragment == nil || updated.Fragment.ID != created.Fragment.ID ||
		updated.CreatedAt != created.CreatedAt {
		t.Fatalf("updated = %+v", updated)
	}

	rec, env = alice.do(t, http.MethodPost, "/api/v1/trinovel/novels",
		strings.NewReader(`{"protagonist":"沈晚舟","words":["甲","乙"],"content":"正文"}`), "application/json")
	if rec.Code != http.StatusBadRequest || env.ErrorCode == nil || *env.ErrorCode != "INVALID_INPUT" {
		t.Fatalf("非法输入 status = %d, body = %s", rec.Code, rec.Body.String())
	}

	rec, _ = alice.do(t, http.MethodDelete, "/api/v1/trinovel/novels/"+created.ID, nil, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("删除 status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec, env = alice.do(t, http.MethodGet, "/api/v1/trinovel/novels", nil, "")
	if rec.Code != http.StatusOK || string(env.Data) != "[]" {
		t.Fatalf("删除后列表 status = %d, data = %s", rec.Code, env.Data)
	}
	rec, env = alice.do(t, http.MethodDelete, "/api/v1/trinovel/novels/"+created.ID, nil, "")
	if rec.Code != http.StatusNotFound || env.ErrorCode == nil || *env.ErrorCode != "NOT_FOUND" {
		t.Fatalf("重复删除 status = %d, body = %s", rec.Code, rec.Body.String())
	}
}
