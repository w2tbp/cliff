package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func errorCodeOf(t *testing.T, env envelope) string {
	t.Helper()
	if env.ErrorCode == nil {
		t.Fatalf("响应缺少 errorCode: %+v", env)
	}
	return *env.ErrorCode
}

func TestAnalysisHTTPAuthAndValidation(t *testing.T) {
	s := newTestServer(t)
	owner := newAPIClient(t, s, "analysisowner")
	rec, env := owner.do(t, http.MethodPost, "/api/v1/books",
		strings.NewReader(`{"title":"分析书","author":"作者"}`), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("创建书籍 status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(env.Data, &created); err != nil || created.ID == "" {
		t.Fatalf("创建结果 = %s", env.Data)
	}
	base := "/api/v1/books/" + created.ID + "/analysis"

	if anonymous, anonEnv := do(t, s, http.MethodGet, base); anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("匿名总览 status = %d", anonymous.Code)
	} else if code := errorCodeOf(t, anonEnv); code != "UNAUTHENTICATED" {
		t.Fatalf("匿名 errorCode = %s", code)
	}

	overviewRec, overviewEnv := owner.do(t, http.MethodGet, base, nil, "")
	if overviewRec.Code != http.StatusOK || !strings.Contains(string(overviewEnv.Data), `"ready":false`) ||
		!strings.Contains(string(overviewEnv.Data), `"task":null`) {
		t.Fatalf("总览 status = %d, data = %s", overviewRec.Code, overviewEnv.Data)
	}

	estimateRec, estimateEnv := owner.do(t, http.MethodPost, base+"/estimate", nil, "")
	if estimateRec.Code != http.StatusBadRequest || errorCodeOf(t, estimateEnv) != "NO_CHAPTERS" {
		t.Fatalf("无章节估算 status = %d, data = %s", estimateRec.Code, estimateEnv.Data)
	}

	startRec, startEnv := owner.do(t, http.MethodPost, base+"/start",
		strings.NewReader(`{"budget":0}`), "application/json")
	if startRec.Code != http.StatusBadRequest || errorCodeOf(t, startEnv) != "INVALID_INPUT" {
		t.Fatalf("非法预算 status = %d, data = %s", startRec.Code, startEnv.Data)
	}

	intruder := newAPIClient(t, s, "analysisintruder")
	if forbidden, _ := intruder.do(t, http.MethodGet, base, nil, ""); forbidden.Code != http.StatusForbidden {
		t.Fatalf("他人总览 status = %d", forbidden.Code)
	}
	if forbidden, _ := intruder.do(t, http.MethodGet, base+"/scenes", nil, ""); forbidden.Code != http.StatusForbidden {
		t.Fatalf("他人场景目录 status = %d", forbidden.Code)
	}
	if forbidden, _ := intruder.do(t, http.MethodPost, base+"/start",
		strings.NewReader(`{}`), "application/json"); forbidden.Code != http.StatusForbidden {
		t.Fatalf("他人启动分析 status = %d", forbidden.Code)
	}

	missingRec, missingEnv := owner.do(t, http.MethodPut, base+"/scenes/not-exist/edit",
		strings.NewReader(`{"baseSourceSha":"x","overrides":{}}`), "application/json")
	if missingRec.Code != http.StatusNotFound || errorCodeOf(t, missingEnv) != "NOT_FOUND" {
		t.Fatalf("未知场景校正 status = %d, data = %s", missingRec.Code, missingEnv.Data)
	}
	noOverridesRec, noOverridesEnv := owner.do(t, http.MethodPut, base+"/scenes/not-exist/edit",
		strings.NewReader(`{"baseSourceSha":"x"}`), "application/json")
	if noOverridesRec.Code != http.StatusBadRequest || errorCodeOf(t, noOverridesEnv) != "INVALID_INPUT" {
		t.Fatalf("缺少校正内容 status = %d, data = %s", noOverridesRec.Code, noOverridesEnv.Data)
	}
}

func TestAnalysisEstimateAndStartWithoutKey(t *testing.T) {
	s := newTestServer(t)
	reader := newAPIClient(t, s, "analysisimport")
	rec, env := reader.do(t, http.MethodPost, "/api/v1/books",
		strings.NewReader(`{"title":"切书","author":"作者"}`), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("创建书籍 status = %d", rec.Code)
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
	if splitRec, _ := reader.do(t, http.MethodPost, "/api/v1/books/"+created.ID+"/split", nil, ""); splitRec.Code != http.StatusOK {
		t.Fatalf("切章 status = %d, body = %s", splitRec.Code, splitRec.Body.String())
	}

	base := "/api/v1/books/" + created.ID + "/analysis"
	estimateRec, estimateEnv := reader.do(t, http.MethodPost, base+"/estimate", nil, "")
	var estimate struct {
		Chapters int     `json:"chapters"`
		Calls    int     `json:"calls"`
		Cost     float64 `json:"cost"`
	}
	if estimateRec.Code != http.StatusOK || json.Unmarshal(estimateEnv.Data, &estimate) != nil ||
		estimate.Chapters != 2 || estimate.Calls < 2 {
		t.Fatalf("估算 status = %d, data = %s", estimateRec.Code, estimateEnv.Data)
	}

	startRec, startEnv := reader.do(t, http.MethodPost, base+"/start",
		strings.NewReader(`{"budget":100}`), "application/json")
	if startRec.Code != http.StatusBadRequest || errorCodeOf(t, startEnv) != "NO_MODEL_KEY" {
		t.Fatalf("无 Key 启动 status = %d, data = %s", startRec.Code, startEnv.Data)
	}
}
