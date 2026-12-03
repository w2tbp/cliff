package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestManuscriptHTTPFlow(t *testing.T) {
	s := newTestServer(t)
	reader := newAPIClient(t, s, "manuscript")

	rec, env := reader.do(t, http.MethodPost, "/api/v1/books",
		strings.NewReader(`{"title":"切书","author":"作者"}`), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("创建书籍 status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(env.Data, &created); err != nil || created.ID == "" {
		t.Fatalf("创建结果 = %s", env.Data)
	}
	text := "第一章 开端\n" + strings.Repeat("开端正文。", 30) + "\n" +
		"第二章 发展\n" + strings.Repeat("发展正文。", 30) + "\n"
	if uploadRec, _ := reader.upload(t, created.ID, "novel.txt", text); uploadRec.Code != http.StatusOK {
		t.Fatalf("导入 status = %d, body = %s", uploadRec.Code, uploadRec.Body.String())
	}

	previewRec, previewEnv := reader.do(t, http.MethodGet, "/api/v1/books/"+created.ID+"/cleaning/preview", nil, "")
	if previewRec.Code != http.StatusOK || !strings.Contains(string(previewEnv.Data), `"rules"`) {
		t.Fatalf("清洗预览 status = %d, data = %s", previewRec.Code, previewEnv.Data)
	}

	splitRec, splitEnv := reader.do(t, http.MethodPost, "/api/v1/books/"+created.ID+"/split", nil, "")
	if splitRec.Code != http.StatusOK {
		t.Fatalf("切章 status = %d, body = %s", splitRec.Code, splitRec.Body.String())
	}
	var split struct {
		Count    int `json:"count"`
		Chapters []struct {
			ID       string `json:"id"`
			Title    string `json:"title"`
			Position int    `json:"position"`
		} `json:"chapters"`
	}
	if err := json.Unmarshal(splitEnv.Data, &split); err != nil || split.Count != 2 || len(split.Chapters) != 2 {
		t.Fatalf("切章结果 = %s, err = %v", splitEnv.Data, err)
	}

	listRec, listEnv := reader.do(t, http.MethodGet, "/api/v1/books/"+created.ID+"/chapters", nil, "")
	if listRec.Code != http.StatusOK || !strings.Contains(string(listEnv.Data), split.Chapters[0].ID) {
		t.Fatalf("章节列表 status = %d, data = %s", listRec.Code, listEnv.Data)
	}

	contentRec, contentEnv := reader.do(t, http.MethodGet,
		"/api/v1/books/"+created.ID+"/chapters/"+split.Chapters[0].ID, nil, "")
	var content struct {
		Chapter struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"chapter"`
		Content string `json:"content"`
	}
	if contentRec.Code != http.StatusOK || json.Unmarshal(contentEnv.Data, &content) != nil ||
		content.Chapter.ID != split.Chapters[0].ID || !strings.HasPrefix(content.Content, "第一章 开端") {
		t.Fatalf("章节正文 status = %d, data = %s", contentRec.Code, contentEnv.Data)
	}

	renameRec, renameEnv := reader.do(t, http.MethodPatch,
		"/api/v1/books/"+created.ID+"/chapters/"+split.Chapters[0].ID,
		strings.NewReader(`{"title":"改过的标题"}`), "application/json")
	if renameRec.Code != http.StatusOK || !strings.Contains(string(renameEnv.Data), "改过的标题") {
		t.Fatalf("改名 status = %d, data = %s", renameRec.Code, renameEnv.Data)
	}

	other := newAPIClient(t, s, "intruder")
	if forbidden, _ := other.do(t, http.MethodGet, "/api/v1/books/"+created.ID+"/chapters", nil, ""); forbidden.Code != http.StatusForbidden {
		t.Fatalf("他人章节列表 status = %d", forbidden.Code)
	}
	if forbidden, _ := other.do(t, http.MethodGet,
		"/api/v1/books/"+created.ID+"/chapters/"+split.Chapters[0].ID, nil, ""); forbidden.Code != http.StatusForbidden {
		t.Fatalf("他人章节正文 status = %d", forbidden.Code)
	}
	if missing, _ := reader.do(t, http.MethodGet, "/api/v1/books/"+created.ID+"/chapters/missing", nil, ""); missing.Code != http.StatusNotFound {
		t.Fatalf("不存在章节 status = %d", missing.Code)
	}

	deleteRec, deleteEnv := reader.do(t, http.MethodDelete,
		"/api/v1/books/"+created.ID+"/chapters/"+split.Chapters[0].ID, nil, "")
	var remaining []struct {
		ID       string `json:"id"`
		Position int    `json:"position"`
	}
	if deleteRec.Code != http.StatusOK || json.Unmarshal(deleteEnv.Data, &remaining) != nil ||
		len(remaining) != 1 || remaining[0].Position != 0 {
		t.Fatalf("删除章节 status = %d, data = %s", deleteRec.Code, deleteEnv.Data)
	}

	bookRec, bookEnv := reader.do(t, http.MethodGet, "/api/v1/books/"+created.ID, nil, "")
	var book struct {
		Status string `json:"status"`
	}
	if bookRec.Code != http.StatusOK || json.Unmarshal(bookEnv.Data, &book) != nil || book.Status != "ready" {
		t.Fatalf("删除后书籍 status = %d, data = %s", bookRec.Code, bookEnv.Data)
	}
}
