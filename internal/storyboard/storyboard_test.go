package storyboard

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
	"cliff/internal/analysis"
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
	t           *testing.T
	db          *store.DB
	books       *book.Service
	ms          *manuscript.Service
	analysisSvc *analysis.Service
	svc         *Service
	analysisAI  *fakeAI
	boardAI     *fakeAI
	owner       string
	bookID      string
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
	settings := ai.ModelSettingsView{
		BaseURL: "https://fake.local", Model: "fake-model", InputPrice: 1, OutputPrice: 2,
	}
	analysisAI := &fakeAI{settings: settings}
	boardAI := &fakeAI{settings: settings}
	if _, err := db.Exec(`
		INSERT INTO accounts(id, username, password_hash, created_at)
		VALUES('owner-1', 'owner', 'hash', '2026-12-03T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	created, err := books.Create(context.Background(), "owner-1", "测试书", "作者")
	if err != nil {
		t.Fatal(err)
	}
	analysisSvc := analysis.New(db, books, ms, analysisAI)
	return &testEnv{
		t: t, db: db, books: books, ms: ms, analysisSvc: analysisSvc,
		svc: New(db, books, analysisSvc, boardAI), analysisAI: analysisAI, boardAI: boardAI,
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

func (e *testEnv) runAnalysis() {
	e.t.Helper()
	e.analysisAI.chatFn = func(context.Context, int, string, string) (ai.Reply, error) {
		scene := map[string]any{
			"title": "场景", "type": "normal", "summary": "摘要", "function": "推进", "viewpoint": "他",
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
		body, _ := json.Marshal(map[string]any{"scenes": []any{scene}})
		return ai.Reply{Content: string(body), InputTokens: 100, OutputTokens: 50, RawBody: string(body)}, nil
	}
	task, err := e.analysisSvc.Start(context.Background(), e.owner, e.bookID, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		overview, err := e.analysisSvc.Overview(context.Background(), e.owner, e.bookID)
		if err != nil {
			e.t.Fatal(err)
		}
		if overview.Task != nil && overview.Task.ID == task.ID && overview.Task.Status == analysis.TaskSucceeded {
			return
		}
		if overview.Task != nil && overview.Task.ID == task.ID && overview.Task.Status == analysis.TaskFailed {
			e.t.Fatalf("分析任务失败: %+v", overview.Task)
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.t.Fatal("等待分析任务完成超时")
}

func (e *testEnv) start(budget *float64, feedback string) TaskView {
	e.t.Helper()
	task, err := e.svc.Start(context.Background(), e.owner, e.bookID, budget, feedback)
	if err != nil {
		e.t.Fatal(err)
	}
	return task
}

func (e *testEnv) view() View {
	e.t.Helper()
	view, err := e.svc.View(context.Background(), e.owner, e.bookID)
	if err != nil {
		e.t.Fatal(err)
	}
	return view
}

func (e *testEnv) waitTask(status string) TaskView {
	e.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		view := e.view()
		if view.Task != nil {
			if view.Task.Status == status {
				return *view.Task
			}
			if view.Task.Status == TaskFailed && status != TaskFailed {
				e.t.Fatalf("任务失败: %+v", view.Task)
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.t.Fatalf("等待任务 %s 超时", status)
	return TaskView{}
}

func lanesOf(names ...string) []map[string]any {
	lanes := make([]map[string]any, 0, len(names))
	for i, name := range names {
		lanes = append(lanes, map[string]any{"id": fmt.Sprintf("l%d", i+1), "name": name})
	}
	return lanes
}

func assignmentsFor(indices []int, lanes []string) []map[string]any {
	assignments := make([]map[string]any, 0, len(indices))
	for i, index := range indices {
		assignments = append(assignments, map[string]any{
			"sceneIndex": index, "laneId": lanes[i%len(lanes)],
		})
	}
	return assignments
}

func boardReply(lanes, assignments []map[string]any) ai.Reply {
	body, _ := json.Marshal(map[string]any{"lanes": lanes, "assignments": assignments})
	return ai.Reply{Content: string(body), InputTokens: 120, OutputTokens: 80, RawBody: string(body)}
}

func businessCode(t *testing.T, err error) string {
	t.Helper()
	var businessError *httpx.Error
	if !errors.As(err, &businessError) {
		t.Fatalf("错误不是业务错误: %v", err)
	}
	return businessError.Code
}

func TestGenerateEditAndStale(t *testing.T) {
	env := newTestEnv(t)
	first := "开端正文。开端冲突。\n\n"
	text := first + "发展正文。发展冲突。"
	env.seed(text, []chapterSpan{{"开端", 0, len(first)}, {"发展", len(first), len(text)}})
	env.runAnalysis()
	env.boardAI.chatFn = func(context.Context, int, string, string) (ai.Reply, error) {
		return boardReply(lanesOf("主线", "暗线"), assignmentsFor([]int{1, 2}, []string{"l1", "l2"})), nil
	}

	env.start(nil, "")
	env.waitTask(TaskSucceeded)
	view := env.view()
	if !view.Ready || view.Board == nil {
		t.Fatalf("看板未就绪: %+v", view)
	}
	board := view.Board
	if board.Stale || board.EditedAt != nil || len(board.Lanes) != 2 || len(board.Scenes) != 2 {
		t.Fatalf("初始看板 = %+v", board)
	}
	if board.Scenes[0].Lane != "l1" || board.Scenes[1].Lane != "l2" || board.Scenes[0].FromChapter != 1 {
		t.Fatalf("场景归属 = %+v", board.Scenes)
	}
	if env.boardAI.callCount() != 1 {
		t.Fatalf("模型调用次数 = %d，期望 1", env.boardAI.callCount())
	}

	catalog, err := env.analysisSvc.Scenes(context.Background(), env.bookID)
	if err != nil {
		t.Fatal(err)
	}
	s0, s1 := catalog.Scenes[0], catalog.Scenes[1]
	edited, err := env.svc.Edit(context.Background(), env.owner, env.bookID, EditInput{
		Lanes: []LaneEdit{{ID: "l1", Name: "主线剧情"}, {ID: "l2", Name: "感情线"}},
		Assignments: []AssignmentEdit{
			{SceneID: s0.ID, Lane: "l2"}, {SceneID: s1.ID, Lane: "l2"},
		},
		Groups: []GroupEdit{{ID: "g1", Name: "开场合并", SceneIDs: []string{s0.ID, s1.ID}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if edited.Board == nil || edited.Board.EditedAt == nil || len(edited.Board.Groups) != 1 {
		t.Fatalf("校正后看板 = %+v", edited.Board)
	}
	if edited.Board.Scenes[0].Lane != "l2" || edited.Board.Scenes[0].GroupID != "g1" ||
		edited.Board.Lanes[0].Name != "主线剧情" {
		t.Fatalf("校正未生效: %+v", edited.Board)
	}

	title := "改标题"
	if _, err := env.analysisSvc.UpdateSceneEdit(context.Background(), env.owner, env.bookID, s0.ID,
		s0.SourceSHA, analysis.SceneOverrides{Title: &title}); err != nil {
		t.Fatal(err)
	}
	stale := env.view()
	if stale.Board == nil || !stale.Board.Stale {
		t.Fatalf("场景拆解变化后未标记过期: %+v", stale.Board)
	}

	restored, err := env.svc.DeleteEdit(context.Background(), env.owner, env.bookID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Board == nil || restored.Board.EditedAt != nil || len(restored.Board.Groups) != 0 ||
		restored.Board.Scenes[0].Lane != "l1" {
		t.Fatalf("恢复自动标注失败: %+v", restored.Board)
	}
}

func TestAuditFieldsForStoryboardWrites(t *testing.T) {
	env := newTestEnv(t)
	if _, err := env.db.Exec(
		"INSERT INTO accounts(id, username, password_hash, created_at) VALUES('legacy', 'legacy', 'hash', '2026-12-03T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	text := "开端正文。开端冲突。\n\n发展正文。发展冲突。"
	first := "开端正文。开端冲突。\n\n"
	env.seed(text, []chapterSpan{{"开端", 0, len(first)}, {"发展", len(first), len(text)}})
	env.runAnalysis()
	env.boardAI.chatFn = func(context.Context, int, string, string) (ai.Reply, error) {
		return boardReply(lanesOf("主线", "暗线"), assignmentsFor([]int{1, 2}, []string{"l1", "l2"})), nil
	}
	started := env.start(nil, "")
	task := env.waitTask(TaskSucceeded)
	if started.ID != task.ID {
		t.Fatalf("任务 id = %s / %s", started.ID, task.ID)
	}

	var createdBy, updatedBy, createdAt, updatedAt string
	if err := env.db.QueryRow(`
		SELECT created_by, updated_by, created_at, updated_at FROM storyboard_tasks WHERE id = $1`, task.ID).
		Scan(&createdBy, &updatedBy, &createdAt, &updatedAt); err != nil {
		t.Fatal(err)
	}
	if createdBy != env.owner || updatedBy != env.owner || createdAt == "" || updatedAt == "" {
		t.Fatalf("storyboard_tasks 审计 = %s/%s/%s/%s", createdBy, updatedBy, createdAt, updatedAt)
	}

	catalog, err := env.analysisSvc.Scenes(context.Background(), env.bookID)
	if err != nil {
		t.Fatal(err)
	}
	s0, s1 := catalog.Scenes[0], catalog.Scenes[1]
	editInput := EditInput{
		Lanes: []LaneEdit{{ID: "l1", Name: "主线剧情"}, {ID: "l2", Name: "感情线"}},
		Assignments: []AssignmentEdit{
			{SceneID: s0.ID, Lane: "l2"}, {SceneID: s1.ID, Lane: "l2"},
		},
	}
	if _, err := env.svc.Edit(context.Background(), env.owner, env.bookID, editInput); err != nil {
		t.Fatal(err)
	}
	var editedAt string
	if err := env.db.QueryRow(`
		SELECT created_by, updated_by, created_at, updated_at, edited_at FROM storyboard_edits WHERE book_id = $1`,
		env.bookID).Scan(&createdBy, &updatedBy, &createdAt, &updatedAt, &editedAt); err != nil {
		t.Fatal(err)
	}
	if createdBy != env.owner || updatedBy != env.owner || createdAt == "" || createdAt != updatedAt || updatedAt != editedAt {
		t.Fatalf("storyboard_edits 创建审计 = %s/%s/%s/%s (edited_at %s)",
			createdBy, updatedBy, createdAt, updatedAt, editedAt)
	}
	if _, err := env.db.Exec(`
		UPDATE storyboard_edits SET created_at = '2000-01-01T00:00:00Z', updated_at = '2000-01-01T00:00:00Z',
			updated_by = 'legacy' WHERE book_id = $1`, env.bookID); err != nil {
		t.Fatal(err)
	}
	editInput.Lanes[0].Name = "更名主线"
	if _, err := env.svc.Edit(context.Background(), env.owner, env.bookID, editInput); err != nil {
		t.Fatal(err)
	}
	if err := env.db.QueryRow(`
		SELECT created_by, updated_by, created_at, updated_at FROM storyboard_edits WHERE book_id = $1`,
		env.bookID).Scan(&createdBy, &updatedBy, &createdAt, &updatedAt); err != nil {
		t.Fatal(err)
	}
	if createdBy != env.owner || updatedBy != env.owner || createdAt != "2000-01-01T00:00:00Z" ||
		updatedAt == "2000-01-01T00:00:00Z" {
		t.Fatalf("storyboard_edits 更新审计 = %s/%s/%s/%s", createdBy, updatedBy, createdAt, updatedAt)
	}
}

func TestFeedbackRegenerationClearsEdits(t *testing.T) {
	env := newTestEnv(t)
	first := "开端正文。\n\n"
	text := first + "发展正文。"
	env.seed(text, []chapterSpan{{"开端", 0, len(first)}, {"发展", len(first), len(text)}})
	env.runAnalysis()
	env.boardAI.chatFn = func(_ context.Context, call int, _, _ string) (ai.Reply, error) {
		if call == 1 {
			return boardReply(lanesOf("主线", "暗线"), assignmentsFor([]int{1, 2}, []string{"l1", "l2"})), nil
		}
		return boardReply(lanesOf("新主线", "新暗线"), assignmentsFor([]int{1, 2}, []string{"l2", "l1"})), nil
	}
	env.start(nil, "")
	env.waitTask(TaskSucceeded)
	catalog, err := env.analysisSvc.Scenes(context.Background(), env.bookID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.Edit(context.Background(), env.owner, env.bookID, EditInput{
		Lanes: []LaneEdit{{ID: "l1", Name: "主线"}, {ID: "l2", Name: "暗线"}},
		Assignments: []AssignmentEdit{
			{SceneID: catalog.Scenes[0].ID, Lane: "l1"}, {SceneID: catalog.Scenes[1].ID, Lane: "l2"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	env.start(nil, "让暗线更突出")
	env.waitTask(TaskSucceeded)
	if !strings.Contains(env.boardAI.prompt(1), "让暗线更突出") ||
		!strings.Contains(env.boardAI.prompt(1), "上一版泳道结果") {
		t.Fatalf("反馈重生成提示缺失: %s", env.boardAI.prompt(1))
	}
	view := env.view()
	if view.Board == nil || view.Board.EditedAt != nil || len(view.Board.Groups) != 0 {
		t.Fatalf("重生成后旧校正未失效: %+v", view.Board)
	}
	if view.Board.Lanes[0].Name != "新主线" || view.Board.Scenes[0].Lane != "l2" {
		t.Fatalf("重生成结果未生效: %+v", view.Board)
	}
	if env.boardAI.callCount() != 2 {
		t.Fatalf("模型调用次数 = %d，期望 2", env.boardAI.callCount())
	}
}

func TestFailedTaskRetry(t *testing.T) {
	env := newTestEnv(t)
	env.seed("正文。", []chapterSpan{{"第一章", 0, len("正文。")}})
	env.runAnalysis()
	env.boardAI.chatFn = func(_ context.Context, call int, _, _ string) (ai.Reply, error) {
		if call <= 3 {
			return ai.Reply{Content: "{}", InputTokens: 10, OutputTokens: 5}, nil
		}
		return boardReply(lanesOf("主线"), assignmentsFor([]int{1}, []string{"l1"})), nil
	}
	env.start(nil, "")
	failed := env.waitTask(TaskFailed)
	if !strings.Contains(failed.Error, "剧情线标注校验失败") || env.boardAI.callCount() != 3 {
		t.Fatalf("失败任务 = %+v，调用 = %d", failed, env.boardAI.callCount())
	}
	if _, err := env.svc.Retry(context.Background(), env.owner, env.bookID, failed.ID, ""); err != nil {
		t.Fatal(err)
	}
	succeeded := env.waitTask(TaskSucceeded)
	if succeeded.Error != "" || succeeded.DoneScenes != 1 {
		t.Fatalf("重试结果 = %+v", succeeded)
	}
	if view := env.view(); view.Board == nil || len(view.Board.Scenes) != 1 {
		t.Fatalf("重试后看板 = %+v", view.Board)
	}
}

func TestCancelRunningTask(t *testing.T) {
	env := newTestEnv(t)
	env.seed("正文。", []chapterSpan{{"第一章", 0, len("正文。")}})
	env.runAnalysis()
	entered := make(chan struct{}, 1)
	env.boardAI.chatFn = func(ctx context.Context, _ int, _, _ string) (ai.Reply, error) {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return ai.Reply{}, ctx.Err()
	}
	env.start(nil, "")
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("模型调用未开始")
	}
	if _, err := env.svc.Cancel(context.Background(), env.owner, env.bookID, "missing"); err == nil {
		t.Fatal("取消未知任务应失败")
	}
	current := env.view()
	if current.Task == nil {
		t.Fatal("缺少任务")
	}
	if _, err := env.svc.Cancel(context.Background(), env.owner, env.bookID, current.Task.ID); err != nil {
		t.Fatal(err)
	}
	canceled := env.waitTask(TaskCanceled)
	if canceled.DoneScenes != 0 {
		t.Fatalf("取消任务 = %+v", canceled)
	}
}

func TestBatchAlignment(t *testing.T) {
	env := newTestEnv(t)
	env.seedLargeScenes(801)
	env.boardAI.chatFn = func(_ context.Context, _ int, _, user string) (ai.Reply, error) {
		assignments := make([]map[string]any, 0)
		if strings.Contains(user, "第 1/2 批") {
			for i := 1; i <= 800; i++ {
				lane := "l1"
				if i%2 == 0 {
					lane = "l2"
				}
				assignments = append(assignments, map[string]any{"sceneIndex": i, "laneId": lane})
			}
		} else {
			assignments = append(assignments, map[string]any{"sceneIndex": 801, "laneId": "l2"})
		}
		return boardReply(lanesOf("主线", "暗线"), assignments), nil
	}
	estimate, err := env.svc.Estimate(context.Background(), env.owner, env.bookID)
	if err != nil {
		t.Fatal(err)
	}
	if estimate.SceneCount != 801 || estimate.Calls != 2 || estimate.OutputTokens != 801*tokensPerScene {
		t.Fatalf("估算 = %+v", estimate)
	}
	env.start(nil, "")
	env.waitTask(TaskSucceeded)
	if env.boardAI.callCount() != 2 {
		t.Fatalf("模型调用次数 = %d，期望 2", env.boardAI.callCount())
	}
	if !strings.Contains(env.boardAI.prompt(1), "固定剧情线") || !strings.Contains(env.boardAI.prompt(1), "l1 主线") {
		t.Fatalf("后续批次未固定泳道: %s", env.boardAI.prompt(1))
	}
	view := env.view()
	if view.Board == nil || len(view.Board.Scenes) != 801 || len(view.Board.Lanes) != 2 {
		t.Fatalf("看板 = %+v", view.Board)
	}
	last := view.Board.Scenes[800]
	if last.Lane != "l2" || last.Ordinal != 801 {
		t.Fatalf("末场景 = %+v", last)
	}
	if view.Task == nil || view.Task.TotalScenes != 801 || view.Task.DoneScenes != 801 {
		t.Fatalf("任务 = %+v", view.Task)
	}
}

func (e *testEnv) seedLargeScenes(count int) {
	e.t.Helper()
	tx, err := e.db.Begin()
	if err != nil {
		e.t.Fatal(err)
	}
	defer tx.Rollback()
	now := "2026-12-03T00:00:00Z"
	if _, err := tx.Exec(`
		INSERT INTO analysis_tasks(id, book_id, owner_id, status, model, prompt_version, budget,
			estimate, total_chapters, done_chapters, failed_chapters, input_tokens, output_tokens,
			cost, error, created_at, updated_at)
		VALUES('analysis-task', $1, 'owner-1', 'SUCCEEDED', 'fake', 'scene-v1', NULL,
			0, $2, $3, 0, 0, 0, 0, '', $4, $5)`, e.bookID, count, count, now, now); err != nil {
		e.t.Fatal(err)
	}
	analysisJSON, _ := json.Marshal(analysis.SceneAnalysis{
		Title: "场景", Type: "normal", Summary: "摘要", Function: "推进", Viewpoint: "他",
		Emotion: analysis.Emotion{From: "平静", To: "紧张"},
	})
	for i := 1; i <= count; i++ {
		chapterID := fmt.Sprintf("chapter-%d", i)
		sha := fmt.Sprintf("sha-%d", i)
		if _, err := tx.Exec(`
			INSERT INTO chapters(id, book_id, position, title, start_offset, end_offset,
				char_count, content_sha, confidence, abnormal)
			VALUES($1, $2, $3, $4, 0, 100, 100, $5, 'manual', '')`,
			chapterID, e.bookID, i, fmt.Sprintf("第%d章", i), sha); err != nil {
			e.t.Fatal(err)
		}
		if _, err := tx.Exec(`
			INSERT INTO chapter_analyses(id, task_id, book_id, chapter_id, chapter_sha, status,
				attempts, cached, cache_key, result_json, raw_response, history_json, input_tokens,
				output_tokens, elapsed_ms, error, updated_at)
			VALUES($1, 'analysis-task', $2, $3, $4, 'SUCCEEDED', 1, FALSE, '', '{}', '', '[]', 0, 0, 0, '', $5)`,
			fmt.Sprintf("ca-%d", i), e.bookID, chapterID, sha, now); err != nil {
			e.t.Fatal(err)
		}
		segments := fmt.Sprintf(`[{"chapterId":%q,"startOffset":0,"endOffset":100}]`, chapterID)
		if _, err := tx.Exec(`
			INSERT INTO scenes(id, book_id, ordinal, title, type, segments_json, analysis_json, source_sha, created_at)
			VALUES($1, $2, $3, $4, 'normal', $5, $6, $7, $8)`,
			fmt.Sprintf("scene-%d", i), e.bookID, i, fmt.Sprintf("场景%d", i),
			segments, string(analysisJSON), sha, now); err != nil {
			e.t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		e.t.Fatal(err)
	}
}

func TestGates(t *testing.T) {
	env := newTestEnv(t)
	view := env.view()
	if view.Ready || view.BlockedReason != "请先切章" {
		t.Fatalf("空书看板 = %+v", view)
	}
	if _, err := env.svc.Estimate(context.Background(), env.owner, env.bookID); businessCode(t, err) != "ANALYSIS_REQUIRED" {
		t.Fatalf("估算错误 = %v", err)
	}
	if _, err := env.svc.Start(context.Background(), env.owner, env.bookID, nil, ""); businessCode(t, err) != "ANALYSIS_REQUIRED" {
		t.Fatalf("启动错误 = %v", err)
	}
	if _, err := env.svc.Edit(context.Background(), env.owner, env.bookID, EditInput{}); businessCode(t, err) != "NO_STORYBOARD" {
		t.Fatalf("校正错误 = %v", err)
	}

	env.seed("正文。", []chapterSpan{{"第一章", 0, len("正文。")}})
	env.runAnalysis()
	env.boardAI.connectionErr = httpx.BadRequest("NO_MODEL_KEY", "请先填写 Key")
	if _, err := env.svc.Start(context.Background(), env.owner, env.bookID, nil, ""); businessCode(t, err) != "NO_MODEL_KEY" {
		t.Fatalf("无 Key 错误 = %v", err)
	}
	env.boardAI.connectionErr = nil
	budget := 0.000001
	if _, err := env.svc.Start(context.Background(), env.owner, env.bookID, &budget, ""); businessCode(t, err) != "BUDGET_EXCEEDED" {
		t.Fatalf("预算错误 = %v", err)
	}
	tooSmall := 0.0
	if _, err := env.svc.Start(context.Background(), env.owner, env.bookID, &tooSmall, ""); businessCode(t, err) != "INVALID_INPUT" {
		t.Fatalf("预算校验错误 = %v", err)
	}
}

func TestBatchLinesSplitsByRunes(t *testing.T) {
	lines := []sceneLine{
		{Index: 1, ID: "s1", Title: "场景", Summary: strings.Repeat("长", 20000)},
		{Index: 2, ID: "s2", Title: "场景", Summary: strings.Repeat("长", 20000)},
	}
	if batches := batchLines(lines); len(batches) != 2 {
		t.Fatalf("按字数分批 = %d，期望 2", len(batches))
	}
	many := make([]sceneLine, 0, 801)
	for i := 1; i <= 801; i++ {
		many = append(many, sceneLine{Index: i, ID: fmt.Sprintf("s%d", i), Title: "场景"})
	}
	batches := batchLines(many)
	if len(batches) != 2 || len(batches[0]) != 800 || len(batches[1]) != 1 {
		t.Fatalf("按场景数分批 = %+v", batches)
	}
}

func TestValidateFirstCropsLanesAndDropsUnknown(t *testing.T) {
	lines := []sceneLine{{Index: 1, ID: "s1"}, {Index: 2, ID: "s2"}}
	lanes := make([]map[string]any, 0)
	assignments := []map[string]any{
		{"sceneIndex": 1, "laneId": "l1"},
		{"sceneIndex": 2, "laneId": "l9"},
		{"sceneIndex": 99, "laneId": "l1"},
	}
	for i := 1; i <= 9; i++ {
		lanes = append(lanes, map[string]any{"id": fmt.Sprintf("l%d", i), "name": fmt.Sprintf("线%d", i)})
	}
	raw, _ := json.Marshal(map[string]any{"lanes": lanes, "assignments": assignments})
	parsed, problems := validateFirst(string(raw), lines)
	if len(problems) != 0 {
		t.Fatalf("校验失败: %v", problems)
	}
	if len(parsed.Lanes) != maxLanes || parsed.Assignments["s1"] != "l1" || parsed.Assignments["s2"] != "l1" {
		t.Fatalf("裁剪结果 = %+v", parsed)
	}
}

func TestValidateNextFallsBackToFirstLane(t *testing.T) {
	lines := []sceneLine{{Index: 801, ID: "s801"}}
	raw := `{"assignments":[{"sceneIndex":801,"laneId":"unknown"}]}`
	parsed, problems := validateNext(raw, lines, []LaneView{{ID: "l1", Name: "主线"}, {ID: "l2", Name: "暗线"}})
	if len(problems) != 0 || parsed.Assignments["s801"] != "l1" {
		t.Fatalf("对齐结果 = %+v, problems = %v", parsed, problems)
	}
}

func TestValidateEditRules(t *testing.T) {
	scenes := []analysis.SceneView{{ID: "s1"}, {ID: "s2"}, {ID: "s3"}}
	lanes := []LaneEdit{{ID: "l1", Name: "主线"}}
	validAssignments := []AssignmentEdit{
		{SceneID: "s1", Lane: "l1"}, {SceneID: "s2", Lane: "l1"}, {SceneID: "s3", Lane: "l1"},
	}
	if _, err := validateEdit(EditInput{Lanes: lanes, Assignments: validAssignments[:2]}, scenes); businessCode(t, err) != "INVALID_INPUT" {
		t.Fatalf("缺失归属错误 = %v", err)
	}
	if _, err := validateEdit(EditInput{
		Lanes: lanes, Assignments: validAssignments,
		Groups: []GroupEdit{{ID: "g1", Name: "组", SceneIDs: []string{"s1", "s3"}}},
	}, scenes); businessCode(t, err) != "INVALID_INPUT" {
		t.Fatalf("非连续分组错误 = %v", err)
	}
	if _, err := validateEdit(EditInput{
		Lanes: lanes, Assignments: validAssignments,
		Groups: []GroupEdit{
			{ID: "g1", Name: "组一", SceneIDs: []string{"s1", "s2"}},
			{ID: "g2", Name: "组二", SceneIDs: []string{"s2", "s3"}},
		},
	}, scenes); businessCode(t, err) != "INVALID_INPUT" {
		t.Fatalf("分组重叠错误 = %v", err)
	}
	if _, err := validateEdit(EditInput{
		Lanes: []LaneEdit{{ID: "l1", Name: strings.Repeat("长", 13)}}, Assignments: validAssignments,
	}, scenes); businessCode(t, err) != "INVALID_INPUT" {
		t.Fatalf("泳道名超长错误 = %v", err)
	}
	result, err := validateEdit(EditInput{
		Lanes: lanes, Assignments: validAssignments,
		Groups: []GroupEdit{{ID: "g1", Name: "连续组", SceneIDs: []string{"s2", "s1"}}},
	}, scenes)
	if err != nil || len(result.Groups) != 1 || result.Groups[0].SceneIDs[0] != "s1" {
		t.Fatalf("连续分组结果 = %+v, err = %v", result, err)
	}
}
