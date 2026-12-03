package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAISettingsHTTPFlow(t *testing.T) {
	s := newTestServer(t)
	anonymous := httptest.NewRecorder()
	s.ServeHTTP(anonymous, httptest.NewRequest("GET", "/api/v1/ai/settings", nil))
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("未登录 status = %d", anonymous.Code)
	}

	reader := newAPIClient(t, s, "reader")
	rec, env := reader.do(t, http.MethodGet, "/api/v1/ai/settings", nil, "")
	var view struct {
		BaseURL   string  `json:"baseUrl"`
		Model     string  `json:"model"`
		HasKey    bool    `json:"hasKey"`
		UpdatedAt *string `json:"updatedAt"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(env.Data, &view) != nil {
		t.Fatalf("读取设置 status = %d, data = %s", rec.Code, env.Data)
	}
	if view.BaseURL != "https://api.deepseek.com" || view.Model != "deepseek-chat" ||
		view.HasKey || view.UpdatedAt != nil {
		t.Fatalf("默认设置 = %+v", view)
	}

	noKey, noKeyEnv := reader.do(t, http.MethodPost, "/api/v1/ai/test", strings.NewReader(`{}`), "application/json")
	if noKey.Code != http.StatusBadRequest || noKeyEnv.ErrorCode == nil || *noKeyEnv.ErrorCode != "NO_MODEL_KEY" {
		t.Fatalf("无 Key 测试 status = %d, body = %s", noKey.Code, noKey.Body.String())
	}

	secret := "sk-http-secret-9527"
	body := `{"baseUrl":"https://api.deepseek.com","model":"deepseek-chat",` +
		`"inputPrice":2,"outputPrice":8,"apiKey":"` + secret + `"}`
	saved, savedEnv := reader.do(t, http.MethodPut, "/api/v1/ai/settings", strings.NewReader(body), "application/json")
	if saved.Code != http.StatusOK || !strings.Contains(string(savedEnv.Data), `"hasKey":true`) {
		t.Fatalf("保存设置 status = %d, body = %s", saved.Code, saved.Body.String())
	}
	if strings.Contains(saved.Body.String(), secret) {
		t.Fatal("保存响应泄露 Key")
	}
	readAgain, readEnv := reader.do(t, http.MethodGet, "/api/v1/ai/settings", nil, "")
	if readAgain.Code != http.StatusOK || strings.Contains(readAgain.Body.String(), secret) ||
		!strings.Contains(string(readEnv.Data), `"hasKey":true`) {
		t.Fatalf("读取响应 status = %d, body = %s", readAgain.Code, readAgain.Body.String())
	}

	other := newAPIClient(t, s, "other")
	_, otherEnv := other.do(t, http.MethodGet, "/api/v1/ai/settings", nil, "")
	if strings.Contains(string(otherEnv.Data), `"hasKey":true`) {
		t.Fatal("其他账号不应看到 Key 状态")
	}

	for _, testCase := range []struct{ baseURL, code string }{
		{"ftp://api.deepseek.com", "INVALID_BASE_URL"},
		{"https://10.0.0.1", "SSRF_BLOCKED"},
	} {
		invalidBody := `{"baseUrl":"` + testCase.baseURL + `","model":"m","inputPrice":1,"outputPrice":1}`
		bad, badEnv := reader.do(t, http.MethodPut, "/api/v1/ai/settings", strings.NewReader(invalidBody), "application/json")
		if bad.Code != http.StatusBadRequest || badEnv.ErrorCode == nil || *badEnv.ErrorCode != testCase.code {
			t.Fatalf("非法 BaseURL %s status = %d, body = %s", testCase.baseURL, bad.Code, bad.Body.String())
		}
	}

	cleared, clearedEnv := reader.do(t, http.MethodDelete, "/api/v1/ai/key", nil, "")
	if cleared.Code != http.StatusOK || strings.Contains(string(clearedEnv.Data), `"hasKey":true`) {
		t.Fatalf("清除 Key status = %d, body = %s", cleared.Code, cleared.Body.String())
	}
	againNoKey, againEnv := reader.do(t, http.MethodPost, "/api/v1/ai/test", strings.NewReader(`{}`), "application/json")
	if againNoKey.Code != http.StatusBadRequest || againEnv.ErrorCode == nil || *againEnv.ErrorCode != "NO_MODEL_KEY" {
		t.Fatalf("清除后测试 status = %d, body = %s", againNoKey.Code, againNoKey.Body.String())
	}
}
