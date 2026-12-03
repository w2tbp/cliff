package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestStoryboardHTTPAuthAndGates(t *testing.T) {
	s := newTestServer(t)
	owner := newAPIClient(t, s, "storyowner")
	rec, env := owner.do(t, http.MethodPost, "/api/v1/books",
		strings.NewReader(`{"title":"故事书","author":"作者"}`), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("创建书籍 status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(env.Data, &created); err != nil || created.ID == "" {
		t.Fatalf("创建结果 = %s", env.Data)
	}
	base := "/api/v1/books/" + created.ID + "/storyboard"

	if anonymous, anonEnv := do(t, s, http.MethodGet, base); anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("匿名看板 status = %d", anonymous.Code)
	} else if code := errorCodeOf(t, anonEnv); code != "UNAUTHENTICATED" {
		t.Fatalf("匿名 errorCode = %s", code)
	}

	viewRec, viewEnv := owner.do(t, http.MethodGet, base, nil, "")
	if viewRec.Code != http.StatusOK || !strings.Contains(string(viewEnv.Data), `"ready":false`) ||
		!strings.Contains(string(viewEnv.Data), `"board":null`) {
		t.Fatalf("看板 status = %d, data = %s", viewRec.Code, viewEnv.Data)
	}

	estimateRec, estimateEnv := owner.do(t, http.MethodPost, base+"/estimate", nil, "")
	if estimateRec.Code != http.StatusConflict || errorCodeOf(t, estimateEnv) != "ANALYSIS_REQUIRED" {
		t.Fatalf("无场景估算 status = %d, data = %s", estimateRec.Code, estimateEnv.Data)
	}

	startRec, startEnv := owner.do(t, http.MethodPost, base+"/start",
		strings.NewReader(`{}`), "application/json")
	if startRec.Code != http.StatusConflict || errorCodeOf(t, startEnv) != "ANALYSIS_REQUIRED" {
		t.Fatalf("无场景启动 status = %d, data = %s", startRec.Code, startEnv.Data)
	}

	budgetRec, budgetEnv := owner.do(t, http.MethodPost, base+"/start",
		strings.NewReader(`{"budget":0}`), "application/json")
	if budgetRec.Code != http.StatusBadRequest || errorCodeOf(t, budgetEnv) != "INVALID_INPUT" {
		t.Fatalf("非法预算 status = %d, data = %s", budgetRec.Code, budgetEnv.Data)
	}

	editRec, editEnv := owner.do(t, http.MethodPut, base+"/edit",
		strings.NewReader(`{"lanes":[{"id":"l1","name":"主线"}],"assignments":[],"groups":[]}`), "application/json")
	if editRec.Code != http.StatusNotFound || errorCodeOf(t, editEnv) != "NO_STORYBOARD" {
		t.Fatalf("未生成校正 status = %d, data = %s", editRec.Code, editEnv.Data)
	}

	retryRec, retryEnv := owner.do(t, http.MethodPost, base+"/missing/retry", nil, "")
	if retryRec.Code != http.StatusNotFound || errorCodeOf(t, retryEnv) != "NOT_FOUND" {
		t.Fatalf("未知任务重试 status = %d, data = %s", retryRec.Code, retryEnv.Data)
	}

	intruder := newAPIClient(t, s, "storyintruder")
	if forbidden, _ := intruder.do(t, http.MethodGet, base, nil, ""); forbidden.Code != http.StatusForbidden {
		t.Fatalf("他人看板 status = %d", forbidden.Code)
	}
	if forbidden, _ := intruder.do(t, http.MethodPost, base+"/start",
		strings.NewReader(`{}`), "application/json"); forbidden.Code != http.StatusForbidden {
		t.Fatalf("他人启动 status = %d", forbidden.Code)
	}
}
