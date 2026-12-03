package server

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type apiClient struct {
	server *Server
	cookie *http.Cookie
	csrf   string
}

func newAPIClient(t *testing.T, s *Server, username string) *apiClient {
	t.Helper()
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/auth/csrf", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("csrf status = %d", rec.Code)
	}
	cookie := findSessionCookie(t, rec)
	token := sessionCSRF(t, rec)

	body, err := json.Marshal(map[string]string{"username": username, "password": "password123"})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("POST", "/api/v1/auth/register", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(cookie)
	request.Header.Set("X-CSRF-TOKEN", token)
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, request)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register %s status = %d, body = %s", username, rec.Code, rec.Body.String())
	}
	client := &apiClient{server: s, cookie: findSessionCookie(t, rec)}
	client.csrf = client.csrfToken(t)
	return client
}

func findSessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == "CLIFF_SESSION" {
			return cookie
		}
	}
	t.Fatal("响应缺少 CLIFF_SESSION Cookie")
	return nil
}

func sessionCSRF(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var env envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	var data struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil || data.Token == "" {
		t.Fatalf("CSRF 响应异常: %s", rec.Body.String())
	}
	return data.Token
}

func (c *apiClient) csrfToken(t *testing.T) string {
	t.Helper()
	rec, _ := c.do(t, http.MethodGet, "/api/v1/auth/csrf", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("csrf status = %d", rec.Code)
	}
	return sessionCSRF(t, rec)
}

func (c *apiClient) do(t *testing.T, method, target string, body io.Reader, contentType string) (*httptest.ResponseRecorder, envelope) {
	t.Helper()
	request := httptest.NewRequest(method, target, body)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	request.AddCookie(c.cookie)
	if method != http.MethodGet {
		request.Header.Set("X-CSRF-TOKEN", c.csrf)
	}
	rec := httptest.NewRecorder()
	c.server.ServeHTTP(rec, request)
	var env envelope
	if rec.Body.Len() > 0 && strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("%s %s 响应不是信封: %v", method, target, err)
		}
	}
	return rec, env
}

func (c *apiClient) upload(t *testing.T, bookID, filename, content string) (*httptest.ResponseRecorder, envelope) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return c.do(t, http.MethodPost, "/api/v1/books/"+bookID+"/import", &body, writer.FormDataContentType())
}

func TestBookAndImportHTTPFlow(t *testing.T) {
	s := newTestServer(t)
	reader := newAPIClient(t, s, "reader")

	rec, env := reader.do(t, http.MethodPost, "/api/v1/books",
		strings.NewReader(`{"title":"测试书","author":"作者"}`), "application/json")
	if rec.Code != http.StatusCreated || env.Code != 200 {
		t.Fatalf("创建书籍 status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(env.Data, &created); err != nil || created.ID == "" || created.Status != "empty" {
		t.Fatalf("创建结果 = %+v, err = %v", created, err)
	}

	listRec, listEnv := reader.do(t, http.MethodGet, "/api/v1/books", nil, "")
	if listRec.Code != http.StatusOK || !strings.Contains(string(listEnv.Data), created.ID) {
		t.Fatalf("列表 status = %d, data = %s", listRec.Code, listEnv.Data)
	}

	uploadRec, uploadEnv := reader.upload(t, created.ID, "novel.txt", "\uFEFF第一章 开端\r\n少年推开木门。")
	if uploadRec.Code != http.StatusOK {
		t.Fatalf("导入 status = %d, body = %s", uploadRec.Code, uploadRec.Body.String())
	}
	var source struct {
		Filename string `json:"filename"`
		Encoding string `json:"encoding"`
		Preview  string `json:"preview"`
	}
	if err := json.Unmarshal(uploadEnv.Data, &source); err != nil {
		t.Fatal(err)
	}
	if source.Filename != "novel.txt" || source.Encoding != "UTF-8" || source.Preview == "" {
		t.Fatalf("来源 = %+v", source)
	}

	sourceRec, _ := reader.do(t, http.MethodGet, "/api/v1/books/"+created.ID+"/source", nil, "")
	if sourceRec.Code != http.StatusOK {
		t.Fatalf("读取来源 status = %d", sourceRec.Code)
	}

	bookRec, bookEnv := reader.do(t, http.MethodGet, "/api/v1/books/"+created.ID, nil, "")
	var book struct {
		Status string `json:"status"`
	}
	if bookRec.Code != http.StatusOK || json.Unmarshal(bookEnv.Data, &book) != nil || book.Status != "imported" {
		t.Fatalf("书籍详情 status = %d, data = %s", bookRec.Code, bookEnv.Data)
	}

	other := newAPIClient(t, s, "other")
	if forbidden, _ := other.do(t, http.MethodGet, "/api/v1/books/"+created.ID, nil, ""); forbidden.Code != http.StatusForbidden {
		t.Fatalf("他人读取 status = %d", forbidden.Code)
	}
	if missing, _ := other.do(t, http.MethodGet, "/api/v1/books/missing", nil, ""); missing.Code != http.StatusNotFound {
		t.Fatalf("不存在 status = %d", missing.Code)
	}
	if forbidden, _ := other.upload(t, created.ID, "steal.txt", "正文"); forbidden.Code != http.StatusForbidden {
		t.Fatalf("他人导入 status = %d", forbidden.Code)
	}

	if deleted, _ := reader.do(t, http.MethodDelete, "/api/v1/books/"+created.ID, nil, ""); deleted.Code != http.StatusNoContent {
		t.Fatalf("删除 status = %d", deleted.Code)
	}
	if gone, _ := reader.do(t, http.MethodGet, "/api/v1/books/"+created.ID, nil, ""); gone.Code != http.StatusNotFound {
		t.Fatalf("删除后 status = %d", gone.Code)
	}
}
