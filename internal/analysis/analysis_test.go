package analysis

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"cliff/internal/ai"
	"cliff/internal/book"
	"cliff/internal/httpx"
	"cliff/internal/manuscript"
	"cliff/internal/store"
	"cliff/internal/testdb"
)

type fakeAI struct {
	mu            sync.Mutex
	calls         int
	prompts       []string
	settings      ai.ModelSettingsView
	connectionErr error
	chatFn        func(ctx context.Context, call int, system, user string) (ai.Reply, error)
}

func (f *fakeAI) Settings(context.Context, string) (ai.ModelSettingsView, error) {
	return f.settings, nil
}

func (f *fakeAI) Connection(context.Context, string) (ai.Connection, error) {
	if f.connectionErr != nil {
		return ai.Connection{}, f.connectionErr
	}
	return ai.Connection{Endpoint: ai.Endpoint{
		BaseURL: "https://fake.local", Model: "fake-model", InputPrice: 1, OutputPrice: 2,
	}}, nil
}

func (f *fakeAI) Chat(ctx context.Context, _ ai.Connection, system, user string,
	_ int, _ bool) (ai.Reply, error) {
	f.mu.Lock()
	f.calls++
	call := f.calls
	f.prompts = append(f.prompts, user)
	f.mu.Unlock()
	if f.chatFn == nil {
		return ai.Reply{}, errors.New("没有配置假模型回复")
	}
	_ = system
	return f.chatFn(ctx, call, system, user)
}

func (f *fakeAI) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *fakeAI) prompt(index int) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.prompts[index]
}

type testEnv struct {
	t      *testing.T
	db     *store.DB
	svc    *Service
	fake   *fakeAI
	ms     *manuscript.Service
	owner  string
	bookID string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	db, err := store.Open(testdb.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	books := book.New(db)
	ms := manuscript.New(db, books)
	fake := &fakeAI{settings: ai.ModelSettingsView{
		BaseURL: "https://fake.local", Model: "fake-model", InputPrice: 1, OutputPrice: 2,
	}}
	if _, err := db.Exec(`
		INSERT INTO accounts(id, username, password_hash, created_at)
		VALUES('owner-1', 'owner', 'hash', '2026-12-03T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	created, err := books.Create(context.Background(), "owner-1", "测试书", "作者")
	if err != nil {
		t.Fatal(err)
	}
	return &testEnv{
		t: t, db: db, svc: New(db, books, ms, fake), fake: fake, ms: ms,
		owner: "owner-1", bookID: created.ID,
	}
}

type chapterSpan struct {
	title string
	start int
	end   int
}

func (e *testEnv) seed(text string, spans []chapterSpan) []string {
	e.t.Helper()
	if _, err := e.ms.Import(context.Background(), e.owner, e.bookID, "book.txt", []byte(text), "", false); err != nil {
		e.t.Fatal(err)
	}
	ids := make([]string, 0, len(spans))
	for index, span := range spans {
		id := fmt.Sprintf("chapter-%d", index+1)
		content := text[span.start:span.end]
		sum := sha256.Sum256([]byte(content))
		if _, err := e.db.Exec(`
			INSERT INTO chapters(id, book_id, position, title, start_offset, end_offset,
				char_count, content_sha, confidence, abnormal)
			VALUES($1, $2, $3, $4, $5, $6, $7, $8, 'manual', '')`,
			id, e.bookID, index+1, span.title, span.start, span.end,
			utf8.RuneCountInString(content), hex.EncodeToString(sum[:])); err != nil {
			e.t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

func (e *testEnv) chapter(id string) manuscript.Chapter {
	e.t.Helper()
	chapters, err := e.ms.ListChapters(context.Background(), e.bookID)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, chapter := range chapters {
		if chapter.ID == id {
			return chapter
		}
	}
	e.t.Fatalf("章节 %s 不存在", id)
	return manuscript.Chapter{}
}

func (e *testEnv) waitStatus(taskID, want string) TaskView {
	e.t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		task, err := e.svc.Task(context.Background(), e.owner, e.bookID, taskID)
		if err != nil {
			e.t.Fatal(err)
		}
		if task.Status == want {
			return task
		}
		if task.Status == TaskFailed && want != TaskFailed {
			e.t.Fatalf("任务失败: %+v", task)
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.t.Fatalf("等待任务 %s 超时，期望 %s", taskID, want)
	return TaskView{}
}

func (e *testEnv) startTask() TaskView {
	e.t.Helper()
	task, err := e.svc.Start(context.Background(), e.owner, e.bookID, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	return task
}

func sceneJSON(anchor, title string, bridge, open bool) map[string]any {
	scene := map[string]any{
		"bridgeFromPrevious": bridge,
		"openToNext":         open,
		"title":              title,
		"type":               "normal",
		"summary":            "本场景摘要",
		"function":           "推进",
		"viewpoint":          "他",
		"events": []map[string]any{
			{"content": "事件一", "claimType": "fact", "quote": nil},
			{"content": "事件二", "claimType": "inference", "quote": nil},
			{"content": "事件三", "claimType": "evaluation", "quote": nil},
		},
		"characters": []any{},
		"conflict":   nil,
		"emotion":    map[string]any{"from": "平静", "to": "紧张", "trigger": "变故"},
		"hook":       nil,
	}
	if anchor != "" {
		scene["startAnchor"] = anchor
	}
	return scene
}

func scenesReply(scenes ...map[string]any) ai.Reply {
	body, _ := json.Marshal(map[string]any{"scenes": scenes})
	return ai.Reply{Content: string(body), InputTokens: 100, OutputTokens: 50, RawBody: string(body)}
}

func errorCode(t *testing.T, err error) string {
	t.Helper()
	var businessError *httpx.Error
	if !errors.As(err, &businessError) {
		t.Fatalf("错误不是业务错误: %v", err)
	}
	return businessError.Code
}

func TestAnalyzeTaskProducesScenesAndCaches(t *testing.T) {
	env := newTestEnv(t)
	text := "第一段开头，他推门而入。\n门外雨声很大。\n\n" +
		"第二段继续，他看见桌上的信。\n信纸已经泛黄。\n\n***\n\n" +
		"第三段转折，她突然出现。\n两人沉默良久。"
	env.seed(text, []chapterSpan{{title: "第一章", start: 0, end: len(text)}})
	env.fake.chatFn = func(context.Context, int, string, string) (ai.Reply, error) {
		return scenesReply(
			sceneJSON("", "推门而入", false, false),
			sceneJSON("第二段继续，他看见桌上的信。", "看见信件", false, false),
			sceneJSON("第三段转折，她突然出现。", "她突然出现", false, false),
		), nil
	}

	started := env.startTask()
	task := env.waitStatus(started.ID, TaskSucceeded)
	if task.DoneChapters != 1 || task.TotalChapters != 1 {
		t.Fatalf("任务进度 = %+v", task)
	}
	if task.InputTokens != 100 || task.OutputTokens != 50 {
		t.Fatalf("token 统计 = %+v", task)
	}
	if cost := (100*1.0 + 50*2.0) / 1_000_000; task.Cost != cost {
		t.Fatalf("cost = %v, want %v", task.Cost, cost)
	}

	overview, err := env.svc.Overview(context.Background(), env.owner, env.bookID)
	if err != nil {
		t.Fatal(err)
	}
	if !overview.Ready || overview.Analyzed != 1 || overview.Unanalyzed != 0 || overview.Stale != 0 {
		t.Fatalf("overview = %+v", overview)
	}
	if overview.Chapters[0].Status != ChapterSucceeded {
		t.Fatalf("章状态 = %s", overview.Chapters[0].Status)
	}

	catalog, err := env.svc.Scenes(context.Background(), env.bookID)
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Scenes) != 3 {
		t.Fatalf("场景数 = %d", len(catalog.Scenes))
	}
	for index, scene := range catalog.Scenes {
		if scene.Ordinal != index+1 {
			t.Fatalf("ordinal = %d, want %d", scene.Ordinal, index+1)
		}
	}
	if catalog.Scenes[0].Segments[0].StartOffset != 0 {
		t.Fatalf("首场景起点 = %d", catalog.Scenes[0].Segments[0].StartOffset)
	}
	if got, want := catalog.Scenes[1].Segments[0].StartOffset, strings.Index(text, "第二段继续"); got != want {
		t.Fatalf("第二场景起点 = %d, want %d", got, want)
	}
	if got, want := catalog.Scenes[2].Segments[0].StartOffset, strings.Index(text, "第三段转折"); got != want {
		t.Fatalf("第三场景起点 = %d, want %d", got, want)
	}
	if len(catalog.Warnings) != 0 {
		t.Fatalf("warnings = %v", catalog.Warnings)
	}

	second := env.startTask()
	cached := env.waitStatus(second.ID, TaskSucceeded)
	if cached.DoneChapters != 1 {
		t.Fatalf("缓存任务 = %+v", cached)
	}
	if env.fake.callCount() != 1 {
		t.Fatalf("缓存命中仍调用了模型: %d 次", env.fake.callCount())
	}
	if cached.Cost != 0 {
		t.Fatalf("缓存任务费用 = %v", cached.Cost)
	}
	overview, err = env.svc.Overview(context.Background(), env.owner, env.bookID)
	if err != nil {
		t.Fatal(err)
	}
	if overview.Chapters[0].Status != ChapterCached || !overview.Chapters[0].Cached {
		t.Fatalf("缓存后章状态 = %+v", overview.Chapters[0])
	}
}

func TestAuditFieldsForAnalysisWrites(t *testing.T) {
	env := newTestEnv(t)
	if _, err := env.db.Exec(
		"INSERT INTO accounts(id, username, password_hash, created_at) VALUES('legacy', 'legacy', 'hash', '2026-12-03T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	text := "他走进屋子，看见桌上有一封信。"
	chapterIDs := env.seed(text, []chapterSpan{{title: "审计章", start: 0, end: len(text)}})
	env.fake.chatFn = func(context.Context, int, string, string) (ai.Reply, error) {
		return scenesReply(sceneJSON("", "推门而入", false, false)), nil
	}
	started := env.startTask()
	task := env.waitStatus(started.ID, TaskSucceeded)

	readAudit := func(query string, args ...any) (string, string, string, string) {
		t.Helper()
		var createdBy, updatedBy, createdAt, updatedAt string
		if err := env.db.QueryRow(query, args...).Scan(&createdBy, &updatedBy, &createdAt, &updatedAt); err != nil {
			t.Fatal(err)
		}
		return createdBy, updatedBy, createdAt, updatedAt
	}

	if createdBy, updatedBy, createdAt, updatedAt := readAudit(
		`SELECT created_by, updated_by, created_at, updated_at FROM analysis_tasks WHERE id = $1`, task.ID,
	); createdBy != env.owner || updatedBy != env.owner || createdAt == "" || updatedAt == "" {
		t.Fatalf("analysis_tasks 审计 = %s/%s/%s/%s", createdBy, updatedBy, createdAt, updatedAt)
	}

	if createdBy, updatedBy, createdAt, updatedAt := readAudit(
		`SELECT created_by, updated_by, created_at, updated_at FROM chapter_analyses WHERE task_id = $1 LIMIT 1`, task.ID,
	); createdBy != env.owner || updatedBy != env.owner || createdAt == "" || updatedAt == "" {
		t.Fatalf("chapter_analyses 审计 = %s/%s/%s/%s", createdBy, updatedBy, createdAt, updatedAt)
	}

	if createdBy, updatedBy, createdAt, updatedAt := readAudit(
		`SELECT created_by, updated_by, created_at, updated_at FROM scenes WHERE book_id = $1 ORDER BY ordinal LIMIT 1`, env.bookID,
	); createdBy != env.owner || updatedBy != env.owner || createdAt == "" || updatedAt == "" {
		t.Fatalf("scenes 审计 = %s/%s/%s/%s", createdBy, updatedBy, createdAt, updatedAt)
	}

	catalog, err := env.svc.Scenes(context.Background(), env.bookID)
	if err != nil || len(catalog.Scenes) != 1 {
		t.Fatalf("场景目录 = %+v, err = %v", catalog, err)
	}
	scene := catalog.Scenes[0]
	title := "人工标题"
	overrides := SceneOverrides{Title: &title}
	if _, err := env.svc.UpdateSceneEdit(context.Background(), env.owner, env.bookID, scene.ID, scene.SourceSHA, overrides); err != nil {
		t.Fatal(err)
	}
	var editedAt string
	createdBy, updatedBy, createdAt, updatedAt := readAudit(
		`SELECT created_by, updated_by, created_at, updated_at FROM scene_edits WHERE scene_id = $1`, scene.ID)
	if err := env.db.QueryRow("SELECT edited_at FROM scene_edits WHERE scene_id = $1", scene.ID).Scan(&editedAt); err != nil {
		t.Fatal(err)
	}
	if createdBy != env.owner || updatedBy != env.owner || createdAt == "" || createdAt != updatedAt || updatedAt != editedAt {
		t.Fatalf("scene_edits 创建审计 = %s/%s/%s/%s (edited_at %s)",
			createdBy, updatedBy, createdAt, updatedAt, editedAt)
	}
	if _, err := env.db.Exec(
		"UPDATE scene_edits SET created_at = '2000-01-01T00:00:00Z', updated_at = '2000-01-01T00:00:00Z', updated_by = 'legacy' WHERE scene_id = $1",
		scene.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.UpdateSceneEdit(context.Background(), env.owner, env.bookID, scene.ID, scene.SourceSHA, overrides); err != nil {
		t.Fatal(err)
	}
	createdBy, updatedBy, createdAt, updatedAt = readAudit(
		`SELECT created_by, updated_by, created_at, updated_at FROM scene_edits WHERE scene_id = $1`, scene.ID)
	if createdBy != env.owner || updatedBy != env.owner || createdAt != "2000-01-01T00:00:00Z" || updatedAt == "2000-01-01T00:00:00Z" {
		t.Fatalf("scene_edits 更新审计 = %s/%s/%s/%s", createdBy, updatedBy, createdAt, updatedAt)
	}

	if _, err := env.db.Exec(`
		INSERT INTO scenes(id, book_id, ordinal, title, type, segments_json, analysis_json, source_sha,
			created_at, updated_at, created_by, updated_by)
		VALUES('preserved-scene', $1, 9, '旧场景', 'normal', $2, '{}', 'sha',
			'2000-01-01T00:00:00Z', '2000-01-01T00:00:00Z', 'legacy', 'legacy')`,
		env.bookID, `[{"chapterId":"deleted-chapter","startOffset":0,"endOffset":1}]`); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.RerunChapter(context.Background(), env.owner, env.bookID, chapterIDs[0], ""); err != nil {
		t.Fatal(err)
	}
	if createdBy, updatedBy, createdAt, updatedAt := readAudit(
		`SELECT created_by, updated_by, created_at, updated_at FROM scenes WHERE id = 'preserved-scene'`,
	); createdBy != "legacy" || updatedBy != env.owner || createdAt != "2000-01-01T00:00:00Z" || updatedAt == "2000-01-01T00:00:00Z" {
		t.Fatalf("scenes 保留行更新审计 = %s/%s/%s/%s", createdBy, updatedBy, createdAt, updatedAt)
	}
}

func TestCrossChapterOpenAndBridgeMerge(t *testing.T) {
	env := newTestEnv(t)
	first := "他站在门口，犹豫了很久。\n\n他终于推门进去。"
	second := "屋里空无一人。\n\n他低声喊了一句。"
	text := first + "\n\n" + second
	env.seed(text, []chapterSpan{
		{title: "第一章", start: 0, end: len(first)},
		{title: "第二章", start: len(first) + 2, end: len(text)},
	})
	env.fake.chatFn = func(_ context.Context, call int, _ string, user string) (ai.Reply, error) {
		switch call {
		case 1:
			return scenesReply(sceneJSON("", "门口犹豫", false, true)), nil
		case 2:
			if !strings.Contains(user, "接续要求：上一章末尾场景标记悬空") {
				t.Errorf("第二章提示缺少接续要求: %s", user)
			}
			return scenesReply(sceneJSON("", "屋内呼喊", true, false)), nil
		default:
			t.Fatalf("多余模型调用 %d", call)
			return ai.Reply{}, nil
		}
	}

	started := env.startTask()
	env.waitStatus(started.ID, TaskSucceeded)
	catalog, err := env.svc.Scenes(context.Background(), env.bookID)
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Scenes) != 1 {
		t.Fatalf("跨章合并后场景数 = %d", len(catalog.Scenes))
	}
	scene := catalog.Scenes[0]
	if len(scene.Segments) != 2 {
		t.Fatalf("合并场景段落数 = %d", len(scene.Segments))
	}
	if scene.Segments[0].ChapterID == scene.Segments[1].ChapterID {
		t.Fatalf("合并场景应跨两章: %+v", scene.Segments)
	}
	if scene.Analysis.Title != "门口犹豫" {
		t.Fatalf("合并场景标题 = %s", scene.Analysis.Title)
	}
}

func TestLongChapterSplitsIntoBatches(t *testing.T) {
	env := newTestEnv(t)
	paragraph := strings.Repeat("山间雾气弥漫，", 1000)
	text := paragraph + "\n\n" + paragraph
	env.seed(text, []chapterSpan{{title: "长章", start: 0, end: len(text)}})
	env.fake.chatFn = func(_ context.Context, call int, _ string, user string) (ai.Reply, error) {
		switch call {
		case 1:
			if !strings.Contains(user, "本批：第 1/2 批") {
				t.Errorf("第一批提示异常: %s", user)
			}
			return scenesReply(sceneJSON("", "前半段", false, true)), nil
		case 2:
			if !strings.Contains(user, "本批紧接上一批的悬空段") {
				t.Errorf("第二批提示缺少批间接续: %s", user)
			}
			return scenesReply(sceneJSON("", "后半段", true, false)), nil
		default:
			t.Fatalf("多余模型调用 %d", call)
			return ai.Reply{}, nil
		}
	}

	started := env.startTask()
	env.waitStatus(started.ID, TaskSucceeded)
	if env.fake.callCount() != 2 {
		t.Fatalf("模型调用次数 = %d, want 2", env.fake.callCount())
	}
	row, found, err := env.svc.repo.findChapterAnalysis(context.Background(), started.ID, "chapter-1")
	if err != nil || !found {
		t.Fatalf("找不到章结果: %v", err)
	}
	var result ChapterResult
	if err := json.Unmarshal([]byte(row.ResultJSON), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Scenes) != 1 {
		t.Fatalf("批间合并后场景数 = %d", len(result.Scenes))
	}
	if result.Scenes[0].StartOffset != 0 || result.Scenes[0].EndOffset != len(text) {
		t.Fatalf("合并场景范围 = %d-%d, want 0-%d",
			result.Scenes[0].StartOffset, result.Scenes[0].EndOffset, len(text))
	}
}

func TestAnchorFallbackMergesIntoPreviousScene(t *testing.T) {
	env := newTestEnv(t)
	text := "他走进屋子，看见桌上有一封信，信封没有署名。"
	env.seed(text, []chapterSpan{{title: "独段", start: 0, end: len(text)}})
	env.fake.chatFn = func(context.Context, int, string, string) (ai.Reply, error) {
		return scenesReply(
			sceneJSON("", "进屋", false, false),
			sceneJSON("并不存在的句子", "幻觉", false, false),
		), nil
	}
	started := env.startTask()
	env.waitStatus(started.ID, TaskSucceeded)

	row, found, err := env.svc.repo.findChapterAnalysis(context.Background(), started.ID, "chapter-1")
	if err != nil || !found {
		t.Fatalf("找不到章结果: %v", err)
	}
	var result ChapterResult
	if err := json.Unmarshal([]byte(row.ResultJSON), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Scenes) != 1 {
		t.Fatalf("锚点失效应并入上一场景，实际 %d 个", len(result.Scenes))
	}
	if len(result.Scenes[0].Events) != 6 {
		t.Fatalf("合并后事件数 = %d, want 6", len(result.Scenes[0].Events))
	}
	if len(result.Warnings) == 0 || !strings.Contains(result.Warnings[0], "已并入上一场景") {
		t.Fatalf("warning = %v", result.Warnings)
	}
	catalog, err := env.svc.Scenes(context.Background(), env.bookID)
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Warnings) == 0 || !strings.Contains(catalog.Warnings[0], "第 1 章") {
		t.Fatalf("场景目录 warning = %v", catalog.Warnings)
	}
}

func TestStrongBoundaryViolationExhaustsRepairs(t *testing.T) {
	env := newTestEnv(t)
	text := "开头一段，他起身。\n\n中间一段，他离开。\n\n***\n\n" +
		"转折之后第一行，她来了。\n\n结束行，两人对视。"
	env.seed(text, []chapterSpan{{title: "边界章", start: 0, end: len(text)}})
	env.fake.chatFn = func(context.Context, int, string, string) (ai.Reply, error) {
		return scenesReply(
			sceneJSON("", "开头", false, false),
			sceneJSON("结束行，两人对视。", "结束", false, false),
		), nil
	}

	chapter := env.chapter("chapter-1")
	connection, _ := env.fake.Connection(context.Background(), env.owner)
	outcome, err := env.svc.runChapter(context.Background(), env.bookID, "测试书", chapter, connection, runOptions{})
	if err == nil {
		t.Fatalf("跨越符号边界应失败，结果 = %+v", outcome.result)
	}
	if code := errorCode(t, err); code != "SCENE_INVALID" {
		t.Fatalf("errorCode = %s", code)
	}
	if !strings.Contains(err.Error(), "跨越") {
		t.Fatalf("错误缺少跨越提示: %v", err)
	}
	if env.fake.callCount() != 3 {
		t.Fatalf("修复后仍失败应调用 3 次，实际 %d", env.fake.callCount())
	}
	if !strings.Contains(env.fake.prompt(1), "校验错误") {
		t.Fatalf("第二次调用缺少修复提示: %s", env.fake.prompt(1))
	}
}

func TestRepairRecoversInvalidOutput(t *testing.T) {
	env := newTestEnv(t)
	text := "他走进屋子，看见桌上有一封信。"
	env.seed(text, []chapterSpan{{title: "修复章", start: 0, end: len(text)}})
	env.fake.chatFn = func(_ context.Context, call int, _ string, _ string) (ai.Reply, error) {
		if call == 1 {
			return ai.Reply{Content: "{}", InputTokens: 10, OutputTokens: 5}, nil
		}
		return scenesReply(sceneJSON("", "修复后场景", false, false)), nil
	}

	chapter := env.chapter("chapter-1")
	connection, _ := env.fake.Connection(context.Background(), env.owner)
	outcome, err := env.svc.runChapter(context.Background(), env.bookID, "测试书", chapter, connection, runOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if outcome.attempts != 2 || len(outcome.result.Scenes) != 1 {
		t.Fatalf("outcome = attempts %d, scenes %d", outcome.attempts, len(outcome.result.Scenes))
	}
	if outcome.inputTokens != 110 || outcome.outputTokens != 55 {
		t.Fatalf("token 累计 = %d/%d", outcome.inputTokens, outcome.outputTokens)
	}
}

func TestSceneEditPrecedenceAndStale(t *testing.T) {
	env := newTestEnv(t)
	text := "他走进屋子，看见桌上有一封信。"
	env.seed(text, []chapterSpan{{title: "校正章", start: 0, end: len(text)}})
	env.fake.chatFn = func(context.Context, int, string, string) (ai.Reply, error) {
		return scenesReply(sceneJSON("", "原始标题", false, false)), nil
	}
	started := env.startTask()
	env.waitStatus(started.ID, TaskSucceeded)

	catalog, err := env.svc.Scenes(context.Background(), env.bookID)
	if err != nil || len(catalog.Scenes) != 1 {
		t.Fatalf("场景目录 = %+v, err = %v", catalog, err)
	}
	scene := catalog.Scenes[0]
	title := "人工标题"
	content := "人工校正事件"
	overrides := SceneOverrides{Title: &title, Events: []EventOverride{{Content: &content}}}
	view, err := env.svc.UpdateSceneEdit(context.Background(), env.owner, env.bookID, scene.ID, scene.SourceSHA, overrides)
	if err != nil {
		t.Fatal(err)
	}
	if view.Analysis.Title != title || view.Analysis.Events[0].Content != content || !view.Edited {
		t.Fatalf("校正未生效: %+v", view)
	}
	if view.EditStale {
		t.Fatalf("新校正不应标记失效")
	}

	_, err = env.svc.UpdateSceneEdit(context.Background(), env.owner, env.bookID, scene.ID, "stale-sha", overrides)
	if code := errorCode(t, err); code != "EDIT_STALE" {
		t.Fatalf("过期基线 errorCode = %s", code)
	}
	badTitle := ""
	_, err = env.svc.UpdateSceneEdit(context.Background(), env.owner, env.bookID, scene.ID, scene.SourceSHA,
		SceneOverrides{Title: &badTitle})
	if code := errorCode(t, err); code != "INVALID_INPUT" {
		t.Fatalf("非法标题 errorCode = %s", code)
	}

	restored, err := env.svc.DeleteSceneEdit(context.Background(), env.bookID, scene.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Analysis.Title != "原始标题" || restored.Edited {
		t.Fatalf("撤销校正后 = %+v", restored)
	}
}

func TestRerunChapterBypassesCacheAndInvalidatesEdits(t *testing.T) {
	env := newTestEnv(t)
	text := "他走进屋子，看见桌上有一封信。"
	env.seed(text, []chapterSpan{{title: "重跑章", start: 0, end: len(text)}})
	env.fake.chatFn = func(_ context.Context, call int, _ string, _ string) (ai.Reply, error) {
		if call == 1 {
			return scenesReply(sceneJSON("", "初版标题", false, false)), nil
		}
		return scenesReply(sceneJSON("", "二版标题", false, false)), nil
	}
	started := env.startTask()
	env.waitStatus(started.ID, TaskSucceeded)

	catalog, err := env.svc.Scenes(context.Background(), env.bookID)
	if err != nil || len(catalog.Scenes) != 1 {
		t.Fatalf("场景目录 = %+v, err = %v", catalog, err)
	}
	title := "人工标题"
	if _, err := env.svc.UpdateSceneEdit(context.Background(), env.owner, env.bookID, catalog.Scenes[0].ID,
		catalog.Scenes[0].SourceSHA, SceneOverrides{Title: &title}); err != nil {
		t.Fatal(err)
	}

	task, err := env.svc.RerunChapter(context.Background(), env.owner, env.bookID, "chapter-1", "加强冲突")
	if err != nil {
		t.Fatal(err)
	}
	if env.fake.callCount() != 2 {
		t.Fatalf("反馈重跑应绕缓存，调用次数 = %d", env.fake.callCount())
	}
	if prompt := env.fake.prompt(1); !strings.Contains(prompt, "加强冲突") ||
		!strings.Contains(prompt, "上一版完整拆解") {
		t.Fatalf("重跑提示缺少反馈或上一版: %s", prompt)
	}
	if task.InputTokens != 200 || task.OutputTokens != 100 {
		t.Fatalf("重跑后任务 token = %d/%d", task.InputTokens, task.OutputTokens)
	}

	row, found, err := env.svc.repo.findChapterAnalysis(context.Background(), started.ID, "chapter-1")
	if err != nil || !found {
		t.Fatalf("找不到章结果: %v", err)
	}
	var history []historyEntry
	if err := json.Unmarshal([]byte(row.HistoryJSON), &history); err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].Feedback != "加强冲突" || history[0].PreviousResult == "" {
		t.Fatalf("历史留档 = %+v", history)
	}
	if !strings.Contains(row.ResultJSON, "二版标题") {
		t.Fatalf("结果未更新: %s", row.ResultJSON)
	}

	catalog, err = env.svc.Scenes(context.Background(), env.bookID)
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Scenes) != 1 || catalog.Scenes[0].Analysis.Title != "二版标题" || catalog.Scenes[0].Edited {
		t.Fatalf("重跑后场景 = %+v", catalog.Scenes)
	}
	if catalog.Scenes[0].EditStale {
		t.Fatalf("重跑重建后旧校正应被清除而非标记失效")
	}
}

func TestBudgetAndConnectionErrors(t *testing.T) {
	env := newTestEnv(t)
	_, err := env.svc.Start(context.Background(), env.owner, env.bookID, nil)
	if code := errorCode(t, err); code != "NO_CHAPTERS" {
		t.Fatalf("无章节 errorCode = %s", code)
	}

	text := "他走进屋子，看见桌上有一封信。"
	env.seed(text, []chapterSpan{{title: "预算章", start: 0, end: len(text)}})
	low := 0.001
	_, err = env.svc.Start(context.Background(), env.owner, env.bookID, &low)
	if code := errorCode(t, err); code != "BUDGET_EXCEEDED" {
		t.Fatalf("超预算 errorCode = %s", code)
	}
	zero := 0.0
	_, err = env.svc.Start(context.Background(), env.owner, env.bookID, &zero)
	if code := errorCode(t, err); code != "INVALID_INPUT" {
		t.Fatalf("非法预算 errorCode = %s", code)
	}

	env.fake.connectionErr = httpx.BadRequest("NO_MODEL_KEY", "请先在模型设置中填写 API Key")
	_, err = env.svc.Start(context.Background(), env.owner, env.bookID, nil)
	if code := errorCode(t, err); code != "NO_MODEL_KEY" {
		t.Fatalf("缺 Key errorCode = %s", code)
	}

	estimate, err := env.svc.Estimate(context.Background(), env.owner, env.bookID)
	if err != nil {
		t.Fatal(err)
	}
	if estimate.Chapters != 1 || estimate.Calls != 1 || estimate.InputTokens != 900 || estimate.OutputTokens != 5000 {
		t.Fatalf("估算 = %+v", estimate)
	}
	if want := (900*1.0 + 5000*2.0) / 1_000_000; estimate.Cost != want {
		t.Fatalf("估算费用 = %v, want %v", estimate.Cost, want)
	}
}

func TestCancelRunningTask(t *testing.T) {
	env := newTestEnv(t)
	text := "他走进屋子，看见桌上有一封信。"
	env.seed(text, []chapterSpan{{title: "取消章", start: 0, end: len(text)}})
	entered := make(chan struct{})
	var once sync.Once
	env.fake.chatFn = func(ctx context.Context, _ int, _, _ string) (ai.Reply, error) {
		once.Do(func() { close(entered) })
		<-ctx.Done()
		return ai.Reply{}, ctx.Err()
	}

	started := env.startTask()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("模型调用未开始")
	}
	if _, err := env.svc.Cancel(context.Background(), env.owner, env.bookID, started.ID); err != nil {
		t.Fatal(err)
	}
	env.waitStatus(started.ID, TaskCanceled)

	overview, err := env.svc.Overview(context.Background(), env.owner, env.bookID)
	if err != nil {
		t.Fatal(err)
	}
	if len(overview.Chapters) != 1 || overview.Chapters[0].Status != ChapterPending {
		t.Fatalf("取消后章状态 = %+v", overview.Chapters)
	}
}
