package ai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"cliff/internal/httpx"
	"cliff/internal/store"
	"cliff/internal/testdb"
)

type testEnv struct {
	svc *Service
	db  *store.DB
	dir string
}

func newTestEnv(t *testing.T, guard *EndpointGuard) *testEnv {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(testdb.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec("INSERT INTO accounts(id, username, password_hash, created_at) VALUES('owner', 'owner', 'hash', '2026-12-03T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if guard == nil {
		guard = newTestEndpointGuard(staticResolver("93.184.216.34"))
	}
	svc, err := newService(db, filepath.Join(dir, "model.key"), guard)
	if err != nil {
		t.Fatal(err)
	}
	return &testEnv{svc: svc, db: db, dir: dir}
}

func staticResolver(addresses ...string) resolver {
	parsed := make([]netip.Addr, 0, len(addresses))
	for _, address := range addresses {
		parsed = append(parsed, netip.MustParseAddr(address))
	}
	return func(context.Context, string) ([]netip.Addr, error) {
		return parsed, nil
	}
}

func failingResolver() resolver {
	return func(context.Context, string) ([]netip.Addr, error) {
		return nil, errors.New("dns failure")
	}
}

func errorCode(t *testing.T, err error) string {
	t.Helper()
	var businessError *httpx.Error
	if !errors.As(err, &businessError) {
		t.Fatalf("期望业务错误，得到 %v", err)
	}
	return businessError.Code
}

func TestEndpointGuard(t *testing.T) {
	ctx := context.Background()
	public := newTestEndpointGuard(staticResolver("93.184.216.34"))
	for _, raw := range []string{"https://api.deepseek.com", "https://api.deepseek.com/v1"} {
		if _, err := public.Validate(ctx, raw); err != nil {
			t.Fatalf("Validate(%q) = %v", raw, err)
		}
	}
	cases := map[string]string{
		"http://api.deepseek.com":            "INVALID_BASE_URL",
		"ftp://api.deepseek.com":             "INVALID_BASE_URL",
		"https://user:pass@api.deepseek.com": "INVALID_BASE_URL",
		"https://api.deepseek.com?q=1":       "INVALID_BASE_URL",
		"https://api.deepseek.com#x":         "INVALID_BASE_URL",
		"api.deepseek.com":                   "INVALID_BASE_URL",
		"https:///path":                      "INVALID_BASE_URL",
	}
	for raw, want := range cases {
		if _, err := public.Validate(ctx, raw); errorCode(t, err) != want {
			t.Fatalf("Validate(%q) code = %s, want %s", raw, errorCode(t, err), want)
		}
	}
	if _, err := newTestEndpointGuard(failingResolver()).Validate(ctx, "https://api.deepseek.com"); errorCode(t, err) != "INVALID_BASE_URL" {
		t.Fatalf("DNS 失败应 INVALID_BASE_URL，得到 %v", err)
	}

	blocked := []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254",
		"100.64.0.1", "100.127.255.254", "0.0.0.0", "224.0.0.1", "::1", "fc00::1", "fe80::1",
	}
	for _, address := range blocked {
		guard := newTestEndpointGuard(staticResolver(address))
		if _, err := guard.Validate(ctx, "https://model.example.com"); errorCode(t, err) != "SSRF_BLOCKED" {
			t.Fatalf("地址 %s 应 SSRF_BLOCKED，得到 %v", address, err)
		}
	}
	if _, err := public.Validate(ctx, "https://127.0.0.1"); errorCode(t, err) != "SSRF_BLOCKED" {
		t.Fatalf("字面量回环应 SSRF_BLOCKED，得到 %v", err)
	}

	allow := newTestEndpointGuard(staticResolver("127.0.0.1"), "127.0.0.1:8080")
	parsed, err := allow.Validate(ctx, "http://127.0.0.1:8080")
	if err != nil || parsed.Host != "127.0.0.1:8080" {
		t.Fatalf("白名单放行失败: %v", err)
	}
	if _, err := allow.Validate(ctx, "http://127.0.0.1:9090"); errorCode(t, err) != "INVALID_BASE_URL" {
		t.Fatalf("白名单端口外应拒绝，得到 %v", err)
	}
}

func TestKeyVault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "model.key")
	vault, err := newKeyVault(path)
	if err != nil {
		t.Fatal(err)
	}
	material, err := os.ReadFile(path)
	if err != nil || len(material) != masterKeyBytes {
		t.Fatalf("主密钥长度 = %d, err = %v", len(material), err)
	}
	if runtime.GOOS != "windows" {
		info, statErr := os.Stat(path)
		if statErr != nil {
			t.Fatal(statErr)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("主密钥权限 = %v, want 0600", info.Mode().Perm())
		}
	}
	encrypted, err := vault.encrypt("sk-test-secret")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encrypted.ciphertext), "sk-test-secret") {
		t.Fatal("密文不应包含明文")
	}
	plain, err := vault.decrypt(encrypted.ciphertext, encrypted.nonce)
	if err != nil || plain != "sk-test-secret" {
		t.Fatalf("解密 = %q, err = %v", plain, err)
	}
	reloaded, err := newKeyVault(path)
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := reloaded.decrypt(encrypted.ciphertext, encrypted.nonce); err != nil || plain != "sk-test-secret" {
		t.Fatalf("重载后解密失败: %v", err)
	}
	badNonce := append([]byte(nil), encrypted.nonce...)
	badNonce[0] ^= 0xff
	if _, err := vault.decrypt(encrypted.ciphertext, badNonce); err == nil {
		t.Fatal("错误 nonce 应解密失败")
	}

	broken := filepath.Join(t.TempDir(), "model.key")
	if err := os.WriteFile(broken, []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := newKeyVault(broken); err == nil {
		t.Fatal("损坏的主密钥应报错")
	}
}

func TestAuditFieldsForSettingsAndModelOptions(t *testing.T) {
	env := newTestEnv(t, nil)
	if _, err := env.db.Exec(
		"INSERT INTO accounts(id, username, password_hash, created_at) VALUES('legacy', 'legacy', 'hash', '2026-12-03T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	key := "sk-audit"
	if _, err := env.svc.SaveSettings(ctx, "owner", SettingsInput{
		BaseURL: "https://api.deepseek.com", Model: "deepseek-chat",
		InputPrice: 1, OutputPrice: 2, APIKey: &key,
	}); err != nil {
		t.Fatal(err)
	}
	var createdBy, updatedBy, createdAt, updatedAt string
	if err := env.db.QueryRow(`
		SELECT created_by, updated_by, created_at, updated_at FROM model_settings WHERE user_id = 'owner'`).
		Scan(&createdBy, &updatedBy, &createdAt, &updatedAt); err != nil {
		t.Fatal(err)
	}
	if createdBy != "owner" || updatedBy != "owner" || createdAt == "" || createdAt != updatedAt {
		t.Fatalf("model_settings 审计 = %s/%s/%s/%s", createdBy, updatedBy, createdAt, updatedAt)
	}
	if _, err := env.db.Exec(
		"UPDATE model_settings SET updated_at = '2000-01-01T00:00:00Z', updated_by = 'legacy' WHERE user_id = 'owner'"); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.SaveSettings(ctx, "owner", SettingsInput{
		BaseURL: "https://api.deepseek.com", Model: "deepseek-reasoner", InputPrice: 1, OutputPrice: 2,
	}); err != nil {
		t.Fatal(err)
	}
	if err := env.db.QueryRow(`
		SELECT created_by, updated_by, created_at, updated_at FROM model_settings WHERE user_id = 'owner'`).
		Scan(&createdBy, &updatedBy, &createdAt, &updatedAt); err != nil {
		t.Fatal(err)
	}
	if createdBy != "owner" || updatedBy != "owner" || createdAt == "" || updatedAt == "2000-01-01T00:00:00Z" {
		t.Fatalf("model_settings 更新审计 = %s/%s/%s/%s", createdBy, updatedBy, createdAt, updatedAt)
	}

	if _, err := env.svc.AddModelOption(ctx, "owner", ModelOption{Model: "audit-model", InputPrice: 1, OutputPrice: 2}); err != nil {
		t.Fatal(err)
	}
	if err := env.db.QueryRow(`
		SELECT created_by, updated_by, created_at, updated_at FROM model_options WHERE user_id = 'owner'`).
		Scan(&createdBy, &updatedBy, &createdAt, &updatedAt); err != nil {
		t.Fatal(err)
	}
	if createdBy != "owner" || updatedBy != "owner" || createdAt == "" || createdAt != updatedAt {
		t.Fatalf("model_options 审计 = %s/%s/%s/%s", createdBy, updatedBy, createdAt, updatedAt)
	}
	if _, err := env.db.Exec(
		"UPDATE model_options SET updated_at = '2000-01-01T00:00:00Z', updated_by = 'legacy' WHERE user_id = 'owner'"); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.DeleteModelOption(ctx, "owner", "audit-model"); err != nil {
		t.Fatal(err)
	}
	if err := env.db.QueryRow(`
		SELECT created_by, updated_by, created_at, updated_at FROM model_options WHERE user_id = 'owner'`).
		Scan(&createdBy, &updatedBy, &createdAt, &updatedAt); err != nil {
		t.Fatal(err)
	}
	if createdBy != "owner" || updatedBy != "owner" || createdAt == "" || updatedAt == "2000-01-01T00:00:00Z" {
		t.Fatalf("model_options 更新审计 = %s/%s/%s/%s", createdBy, updatedBy, createdAt, updatedAt)
	}
}

func TestSettingsLifecycle(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()
	view, err := env.svc.Settings(ctx, "owner")
	if err != nil || view.BaseURL != DefaultBaseURL || view.Model != DefaultModel ||
		view.HasKey || view.UpdatedAt != nil {
		t.Fatalf("默认设置 = %+v, err = %v", view, err)
	}

	key := "sk-super-secret-1234"
	saved, err := env.svc.SaveSettings(ctx, "owner", SettingsInput{
		BaseURL: "https://api.deepseek.com/", Model: "deepseek-chat",
		InputPrice: 2, OutputPrice: 8, APIKey: &key,
	})
	if err != nil || !saved.HasKey || saved.BaseURL != "https://api.deepseek.com" || saved.UpdatedAt == nil {
		t.Fatalf("保存设置 = %+v, err = %v", saved, err)
	}
	encoded, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), key) || strings.Contains(string(encoded), "sk-") {
		t.Fatalf("设置响应泄露 Key: %s", encoded)
	}
	var cipher []byte
	if err := env.db.QueryRow("SELECT key_cipher FROM model_settings WHERE user_id = 'owner'").Scan(&cipher); err != nil {
		t.Fatal(err)
	}
	if len(cipher) == 0 || strings.Contains(string(cipher), key) {
		t.Fatal("数据库中的 Key 未加密")
	}

	retained, err := env.svc.SaveSettings(ctx, "owner", SettingsInput{
		BaseURL: "https://api.deepseek.com", Model: "deepseek-reasoner",
		InputPrice: 4, OutputPrice: 16,
	})
	if err != nil || !retained.HasKey || retained.Model != "deepseek-reasoner" {
		t.Fatalf("保留 Key 保存 = %+v, err = %v", retained, err)
	}
	connection, err := env.svc.Connection(ctx, "owner")
	if err != nil || connection.APIKey() != key || connection.Model != "deepseek-reasoner" {
		t.Fatalf("connection = %+v, err = %v", connection, err)
	}
	connectionJSON, _ := json.Marshal(connection)
	if strings.Contains(string(connectionJSON), key) {
		t.Fatalf("Connection 序列化泄露 Key: %s", connectionJSON)
	}

	blank := "   "
	if _, err := env.svc.SaveSettings(ctx, "owner", SettingsInput{
		BaseURL: "https://api.deepseek.com", Model: "deepseek-chat",
		InputPrice: 2, OutputPrice: 8, APIKey: &blank,
	}); err != nil {
		t.Fatal(err)
	}
	if connection, err := env.svc.Connection(ctx, "owner"); err != nil || connection.APIKey() != key {
		t.Fatalf("空 Key 保存后应保留旧 Key: %v", err)
	}

	cleared, err := env.svc.ClearKey(ctx, "owner")
	if err != nil || cleared.HasKey {
		t.Fatalf("清除 Key = %+v, err = %v", cleared, err)
	}
	var nullCipher sql.NullString
	if err := env.db.QueryRow("SELECT key_cipher FROM model_settings WHERE user_id = 'owner'").Scan(&nullCipher); err != nil {
		t.Fatal(err)
	}
	if nullCipher.Valid {
		t.Fatal("清除后 key_cipher 应为 NULL")
	}
	if _, err := env.svc.Connection(ctx, "owner"); errorCode(t, err) != "NO_MODEL_KEY" {
		t.Fatalf("无 Key 应 NO_MODEL_KEY，得到 %v", err)
	}
}

func TestSettingsValidation(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()
	longKey := strings.Repeat("k", 201)
	base := SettingsInput{BaseURL: "https://api.deepseek.com", Model: "deepseek-chat", InputPrice: 2, OutputPrice: 8}
	cases := []struct {
		name  string
		input SettingsInput
		code  string
	}{
		{"空 BaseURL", SettingsInput{Model: "m"}, "INVALID_INPUT"},
		{"HTTP", SettingsInput{BaseURL: "http://api.deepseek.com", Model: "m"}, "INVALID_BASE_URL"},
		{"内网", SettingsInput{BaseURL: "https://10.0.0.1", Model: "m"}, "SSRF_BLOCKED"},
		{"空模型", SettingsInput{BaseURL: base.BaseURL}, "INVALID_INPUT"},
		{"负单价", SettingsInput{BaseURL: base.BaseURL, Model: "m", InputPrice: -1}, "INVALID_INPUT"},
		{"超大单价", SettingsInput{BaseURL: base.BaseURL, Model: "m", OutputPrice: 10001}, "INVALID_INPUT"},
		{"超长 Key", SettingsInput{BaseURL: base.BaseURL, Model: "m", APIKey: &longKey}, "INVALID_INPUT"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if _, err := env.svc.SaveSettings(ctx, "owner", testCase.input); errorCode(t, err) != testCase.code {
				t.Fatalf("code = %s, want %s (err = %v)", errorCode(t, err), testCase.code, err)
			}
		})
	}
}

func TestModelOptionsLifecycle(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()
	options, err := env.svc.ModelOptions(ctx, "owner")
	if err != nil || len(options) != 2 ||
		options[0] != (ModelOption{Model: "deepseek-flash", InputPrice: 2, OutputPrice: 8}) ||
		options[1] != (ModelOption{Model: "deepseek-v4-pro", InputPrice: 9, OutputPrice: 27}) {
		t.Fatalf("默认模型列表 = %+v, err = %v", options, err)
	}

	if _, err := env.svc.AddModelOption(ctx, "owner", ModelOption{Model: "deepseek-v4-pro", InputPrice: 9, OutputPrice: 27}); errorCode(t, err) != "MODEL_EXISTS" {
		t.Fatalf("重复模型应 MODEL_EXISTS，得到 %v", err)
	}
	added, err := env.svc.AddModelOption(ctx, "owner", ModelOption{Model: " deepseek-chat ", InputPrice: 1, OutputPrice: 2})
	if err != nil || len(added) != 3 || added[2].Model != "deepseek-chat" || added[2].InputPrice != 1 {
		t.Fatalf("新增模型 = %+v, err = %v", added, err)
	}

	remaining, err := env.svc.DeleteModelOption(ctx, "owner", "deepseek-flash")
	if err != nil || len(remaining) != 2 || remaining[0].Model != "deepseek-v4-pro" {
		t.Fatalf("删除模型 = %+v, err = %v", remaining, err)
	}
	if _, err := env.svc.DeleteModelOption(ctx, "owner", "deepseek-flash"); errorCode(t, err) != "MODEL_NOT_FOUND" {
		t.Fatalf("删除不存在的模型应 MODEL_NOT_FOUND，得到 %v", err)
	}
	if _, err := env.svc.DeleteModelOption(ctx, "owner", "  "); errorCode(t, err) != "INVALID_INPUT" {
		t.Fatalf("空模型名应 INVALID_INPUT，得到 %v", err)
	}

	for _, model := range []string{"deepseek-v4-pro", "deepseek-chat"} {
		if _, err := env.svc.DeleteModelOption(ctx, "owner", model); err != nil {
			t.Fatal(err)
		}
	}
	emptied, err := env.svc.ModelOptions(ctx, "owner")
	if err != nil || len(emptied) != 0 {
		t.Fatalf("清空后不应回填默认项: %+v, err = %v", emptied, err)
	}

	if _, err := env.db.Exec("INSERT INTO accounts(id, username, password_hash, created_at) VALUES('other', 'other', 'hash', '2026-12-03T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	other, err := env.svc.ModelOptions(ctx, "other")
	if err != nil || len(other) != 2 {
		t.Fatalf("其他账号模型列表 = %+v, err = %v", other, err)
	}

	long := strings.Repeat("m", 65)
	for _, bad := range []ModelOption{
		{Model: " "},
		{Model: long},
		{Model: "m", InputPrice: -1},
		{Model: "m", OutputPrice: 10001},
	} {
		if _, err := env.svc.AddModelOption(ctx, "owner", bad); errorCode(t, err) != "INVALID_INPUT" {
			t.Fatalf("非法模型项 %+v 应 INVALID_INPUT，得到 %v", bad, err)
		}
	}
}

func TestClientChat(t *testing.T) {
	var gotAuth, gotPath string
	var payload map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("请求体解析失败: %v", err)
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}],`+
			`"usage":{"prompt_tokens":7,"completion_tokens":2}}`)
	}))
	defer server.Close()
	guard := newTestEndpointGuard(staticResolver(), strings.TrimPrefix(server.URL, "http://"))
	client := newClient(guard)
	reply, err := client.Chat(context.Background(), Endpoint{
		BaseURL: server.URL, Model: "deepseek-chat", InputPrice: 2, OutputPrice: 8,
	}, "sk-test", "system", "user", 8, true)
	if err != nil {
		t.Fatal(err)
	}
	if reply.Content != "ok" || reply.InputTokens != 7 || reply.OutputTokens != 2 || reply.RawBody == "" {
		t.Fatalf("reply = %+v", reply)
	}
	if gotAuth != "Bearer sk-test" || gotPath != "/chat/completions" {
		t.Fatalf("auth = %q, path = %q", gotAuth, gotPath)
	}
	if payload["model"] != "deepseek-chat" || payload["max_tokens"] != float64(8) ||
		payload["temperature"] != 0.3 || payload["stream"] != false {
		t.Fatalf("payload = %+v", payload)
	}
	format, ok := payload["response_format"].(map[string]any)
	if !ok || format["type"] != "json_object" {
		t.Fatalf("response_format = %+v", payload["response_format"])
	}
}

func TestClientErrorMapping(t *testing.T) {
	cases := []struct {
		status int
		body   string
		code   string
	}{
		{http.StatusUnauthorized, `{}`, "MODEL_AUTH"},
		{http.StatusForbidden, `{}`, "MODEL_AUTH"},
		{http.StatusTooManyRequests, `{}`, "MODEL_RATE_LIMIT"},
		{http.StatusPaymentRequired, `{}`, "MODEL_QUOTA"},
		{http.StatusInternalServerError, `{}`, "MODEL_UNAVAILABLE"},
		{http.StatusOK, `not json`, "MODEL_PARSE"},
		{http.StatusOK, `{"choices":[{"message":{"content":""},"finish_reason":"length"}]}`, "MODEL_PARSE"},
		{http.StatusOK, `{"choices":[{"message":{"content":" "},"finish_reason":"stop"}]}`, "MODEL_PARSE"},
		{http.StatusOK, `{"choices":[]}`, "MODEL_PARSE"},
	}
	for _, testCase := range cases {
		t.Run(fmt.Sprintf("%d-%s", testCase.status, testCase.code), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(testCase.status)
				fmt.Fprint(w, testCase.body)
			}))
			defer server.Close()
			guard := newTestEndpointGuard(staticResolver(), strings.TrimPrefix(server.URL, "http://"))
			client := newClient(guard)
			_, err := client.Chat(context.Background(), Endpoint{BaseURL: server.URL, Model: "m"},
				"k", "s", "u", 8, false)
			if errorCode(t, err) != testCase.code {
				t.Fatalf("code = %s, want %s (err = %v)", errorCode(t, err), testCase.code, err)
			}
		})
	}
}

func TestClientDoesNotFollowRedirects(t *testing.T) {
	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		http.Redirect(w, r, "https://elsewhere.example.com", http.StatusFound)
	}))
	defer server.Close()
	guard := newTestEndpointGuard(staticResolver(), strings.TrimPrefix(server.URL, "http://"))
	client := newClient(guard)
	_, err := client.Chat(context.Background(), Endpoint{BaseURL: server.URL, Model: "m"}, "k", "s", "u", 8, false)
	if errorCode(t, err) != "MODEL_UNAVAILABLE" {
		t.Fatalf("重定向应 MODEL_UNAVAILABLE，得到 %v", err)
	}
	if requests != 1 {
		t.Fatalf("重定向不应被跟随，请求次数 = %d", requests)
	}
}

func TestClientRetriesNetworkErrors(t *testing.T) {
	var attempts int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attempts, 1)
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			t.Error("不支持 Hijack")
			return
		}
		connection, _, err := hijacker.Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		connection.Close()
	}))
	defer server.Close()
	guard := newTestEndpointGuard(staticResolver(), strings.TrimPrefix(server.URL, "http://"))
	client := newClient(guard)
	_, err := client.Chat(context.Background(), Endpoint{BaseURL: server.URL, Model: "m"}, "k", "s", "u", 8, false)
	if errorCode(t, err) != "MODEL_UNAVAILABLE" {
		t.Fatalf("网络错误应 MODEL_UNAVAILABLE，得到 %v", err)
	}
	if got := atomic.LoadInt32(&attempts); got != networkAttempts {
		t.Fatalf("重试次数 = %d, want %d", got, networkAttempts)
	}
}

func TestClientRejectsNonWhitelistedEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("不应发起请求")
	}))
	defer server.Close()
	client := newClient(NewEndpointGuard())
	_, err := client.Chat(context.Background(), Endpoint{BaseURL: server.URL, Model: "m"}, "k", "s", "u", 8, false)
	if errorCode(t, err) != "INVALID_BASE_URL" {
		t.Fatalf("非白名单 http 端点应拒绝，得到 %v", err)
	}
}
