package storyboard

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"cliff/internal/ai"
	"cliff/internal/analysis"
	"cliff/internal/book"
	"cliff/internal/httpx"
	"cliff/internal/store"
)

var (
	errTaskRunning = httpx.Conflict("TASK_RUNNING", "任务正在运行，请稍后再试")
	errNoBoard     = httpx.NotFound("NO_STORYBOARD", "尚未生成故事板")
)

type Service struct {
	books   *book.Service
	scenes  *analysis.Service
	ai      analysis.AIClient
	repo    *repository
	prompts promptBuilder
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
}

func New(db *store.DB, books *book.Service, sceneService *analysis.Service, aiClient analysis.AIClient) *Service {
	return &Service{
		books:   books,
		scenes:  sceneService,
		ai:      aiClient,
		repo:    &repository{db: db},
		prompts: promptBuilder{},
		cancels: make(map[string]context.CancelFunc),
	}
}

type prepared struct {
	bookTitle     string
	totalChapters int
	analyzed      int
	missing       int
	stale         int
	scenes        []analysis.SceneView
	lines         []sceneLine
	signature     string
	ready         bool
	blockedReason string
}

func (s *Service) prepare(ctx context.Context, ownerID, bookID string) (prepared, error) {
	book, err := s.books.Get(ctx, ownerID, bookID)
	if err != nil {
		return prepared{}, err
	}
	overview, err := s.scenes.Overview(ctx, ownerID, bookID)
	if err != nil {
		return prepared{}, err
	}
	catalog, err := s.scenes.Scenes(ctx, bookID)
	if err != nil {
		return prepared{}, err
	}
	p := prepared{
		bookTitle: book.Title, totalChapters: len(overview.Chapters), analyzed: overview.Analyzed,
		missing: overview.Unanalyzed, stale: overview.Stale, scenes: catalog.Scenes,
	}
	p.lines = sceneLines(catalog.Scenes)
	p.signature = signature(catalog.Scenes)
	p.ready = overview.Ready && len(catalog.Scenes) > 0
	p.blockedReason = blockedReason(p.totalChapters, p.missing, p.stale, len(p.scenes))
	return p, nil
}

func blockedReason(chapters, missing, stale, scenes int) string {
	reasons := make([]string, 0, 3)
	if chapters == 0 {
		reasons = append(reasons, "请先切章")
	}
	if missing > 0 {
		reasons = append(reasons, fmt.Sprintf("还有 %d 章未完成场景分析", missing))
	}
	if stale > 0 {
		reasons = append(reasons, fmt.Sprintf("有 %d 章分析已失效，需重新分析", stale))
	}
	if chapters > 0 && missing == 0 && stale == 0 && scenes == 0 {
		reasons = append(reasons, "尚无生效场景")
	}
	return strings.Join(reasons, "；")
}

func (s *Service) View(ctx context.Context, ownerID, bookID string) (View, error) {
	p, err := s.prepare(ctx, ownerID, bookID)
	if err != nil {
		return View{}, err
	}
	view := View{
		Ready: p.ready, TotalChapters: p.totalChapters, AnalyzedChapters: p.analyzed,
		SceneCount: len(p.scenes), MissingAnalyses: p.missing, StaleAnalyses: p.stale,
		BlockedReason: p.blockedReason,
	}
	task, found, err := s.repo.latestTask(ctx, bookID)
	if err != nil {
		return View{}, err
	}
	if found {
		converted := toTaskView(task)
		view.Task = &converted
	}
	boardRow, found, err := s.repo.latestBoard(ctx, bookID)
	if err != nil {
		return View{}, err
	}
	if found {
		board, err := s.buildBoard(ctx, p.scenes, boardRow, p.signature)
		if err != nil {
			return View{}, err
		}
		view.Board = board
	}
	return view, nil
}

func (s *Service) buildBoard(ctx context.Context, scenes []analysis.SceneView,
	row taskRow, currentSignature string) (*BoardView, error) {
	var result boardResult
	if err := json.Unmarshal([]byte(row.ResultJSON), &result); err != nil {
		return nil, httpx.New(http.StatusInternalServerError, "STORYBOARD_INVALID", "故事板数据损坏，请重新生成")
	}
	editedAt := (*string)(nil)
	edit, found, err := s.repo.getEdit(ctx, row.BookID)
	if err != nil {
		return nil, err
	}
	if found && edit.BaseTaskID == row.ID {
		var edited boardResult
		if err := json.Unmarshal([]byte(edit.ResultJSON), &edited); err == nil {
			result = edited
			editedAt = &edit.EditedAt
		}
	}
	board := BoardView{
		TaskID: row.ID, GeneratedAt: row.UpdatedAt, Model: row.Model,
		Stale:    row.SourceSHA == "" || row.SourceSHA != currentSignature,
		EditedAt: editedAt, Lanes: result.Lanes, Scenes: make([]BoardScene, 0, len(scenes)),
		Groups: make([]GroupView, 0),
	}
	if board.Lanes == nil {
		board.Lanes = make([]LaneView, 0)
	}
	laneByScene := make(map[string]string, len(result.Scenes))
	for _, assignment := range result.Scenes {
		laneByScene[assignment.ID] = assignment.Lane
	}
	existing := make(map[string]struct{}, len(scenes))
	for _, scene := range scenes {
		existing[scene.ID] = struct{}{}
	}
	groupByScene := make(map[string]string)
	for _, group := range result.Groups {
		members := make([]string, 0, len(group.SceneIDs))
		for _, id := range group.SceneIDs {
			if _, ok := existing[id]; !ok {
				continue
			}
			members = append(members, id)
			groupByScene[id] = group.ID
		}
		if len(members) == 0 {
			continue
		}
		board.Groups = append(board.Groups, GroupView{ID: group.ID, Name: group.Name, SceneIDs: members})
	}
	for _, scene := range scenes {
		from, to := chapterRange(scene)
		board.Scenes = append(board.Scenes, BoardScene{
			ID: scene.ID, Ordinal: scene.Ordinal, Title: scene.Analysis.Title, Type: scene.Type,
			FromChapter: from, ToChapter: to, FirstChapterID: firstChapterID(scene),
			Conflict: scene.Analysis.Conflict, Emotion: scene.Analysis.Emotion,
			Lane: laneByScene[scene.ID], GroupID: groupByScene[scene.ID],
		})
	}
	return &board, nil
}

type estimateInput struct {
	inputPrice  float64
	outputPrice float64
}

func (s *Service) Estimate(ctx context.Context, ownerID, bookID string) (EstimateView, error) {
	p, err := s.prepare(ctx, ownerID, bookID)
	if err != nil {
		return EstimateView{}, err
	}
	if !p.ready {
		return EstimateView{}, httpx.Conflict("ANALYSIS_REQUIRED", p.blockedReason)
	}
	settings, err := s.ai.Settings(ctx, ownerID)
	if err != nil {
		return EstimateView{}, err
	}
	return estimateFor(p, estimateInput{inputPrice: settings.InputPrice, outputPrice: settings.OutputPrice}), nil
}

func estimateFor(p prepared, prices estimateInput) EstimateView {
	calls := len(batchLines(p.lines))
	inputTokens := 0
	for _, line := range p.lines {
		inputTokens += lineRunes(line)
	}
	inputTokens += calls * promptOverhead
	outputTokens := len(p.scenes) * tokensPerScene
	if outputTokens < minOutputTokens {
		outputTokens = minOutputTokens
	}
	cost := (float64(inputTokens)*prices.inputPrice + float64(outputTokens)*prices.outputPrice) / 1_000_000
	return EstimateView{
		SceneCount: len(p.scenes), Calls: calls, InputTokens: inputTokens,
		OutputTokens: outputTokens, Cost: math.Round(cost*10000) / 10000,
	}
}

func (s *Service) Start(ctx context.Context, ownerID, bookID string, budget *float64, feedback string) (TaskView, error) {
	p, err := s.prepare(ctx, ownerID, bookID)
	if err != nil {
		return TaskView{}, err
	}
	if budget != nil && (*budget <= 0 || *budget > 10000) {
		return TaskView{}, httpx.BadRequest("INVALID_INPUT", "预算需在 0–10000 元之间")
	}
	feedback = strings.TrimSpace(feedback)
	if utf8.RuneCountInString(feedback) > maxFeedbackRunes {
		return TaskView{}, httpx.BadRequest("INVALID_INPUT", "反馈不超过 500 字")
	}
	if !p.ready {
		return TaskView{}, httpx.Conflict("ANALYSIS_REQUIRED", p.blockedReason)
	}
	settings, err := s.ai.Settings(ctx, ownerID)
	if err != nil {
		return TaskView{}, err
	}
	estimate := estimateFor(p, estimateInput{inputPrice: settings.InputPrice, outputPrice: settings.OutputPrice})
	if budget != nil && estimate.Cost > *budget {
		return TaskView{}, httpx.BadRequest("BUDGET_EXCEEDED", "预估费用超出预算，请调高预算")
	}
	connection, err := s.ai.Connection(ctx, ownerID)
	if err != nil {
		return TaskView{}, err
	}
	now := formatTime()
	task := taskRow{
		ID: uuid.NewString(), BookID: bookID, OwnerID: ownerID, Status: TaskRunning, Model: connection.Model,
		PromptVersion: PromptVersion, Budget: budget, Estimate: estimate.Cost,
		TotalScenes: len(p.scenes), CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.insertTask(ctx, task); err != nil {
		return TaskView{}, err
	}
	s.launch(task.ID, bookID, connection, p, feedback, s.previousBoard(ctx, bookID))
	return toTaskView(task), nil
}

func (s *Service) previousBoard(ctx context.Context, bookID string) string {
	board, found, err := s.repo.latestBoard(ctx, bookID)
	if err != nil || !found {
		return ""
	}
	var result boardResult
	if err := json.Unmarshal([]byte(board.ResultJSON), &result); err != nil || len(result.Lanes) == 0 {
		return ""
	}
	compact, err := json.Marshal(struct {
		Lanes []LaneView `json:"lanes"`
	}{Lanes: result.Lanes})
	if err != nil {
		return ""
	}
	return string(compact)
}

func (s *Service) launch(taskID, bookID string, connection ai.Connection, p prepared, feedback, previous string) {
	jobCtx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.cancels[taskID] = cancel
	s.mu.Unlock()
	go func() {
		defer func() {
			s.mu.Lock()
			delete(s.cancels, taskID)
			s.mu.Unlock()
			cancel()
		}()
		s.runTask(jobCtx, taskID, bookID, connection, p, feedback, previous)
	}()
}

func (s *Service) runTask(ctx context.Context, taskID, bookID string, connection ai.Connection,
	p prepared, feedback, previous string) {
	task, found, err := s.repo.findTask(context.Background(), bookID, taskID)
	if err != nil || !found {
		return
	}
	assignments := make(map[string]string, len(p.scenes))
	lanes := make([]LaneView, 0)
	rawParts := make([]string, 0)
	batches := batchLines(p.lines)
	for index, batch := range batches {
		if ctx.Err() != nil {
			s.finishTask(task, TaskCanceled, "")
			return
		}
		first := index == 0
		var basePrompt string
		if first {
			basePrompt = s.prompts.firstUser(p.bookTitle, len(p.lines), 1, len(batches), batch, previous, feedback)
		} else {
			basePrompt = s.prompts.nextUser(p.bookTitle, len(p.lines), index+1, len(batches), lanes, batch, feedback)
		}
		parsed, raw, inputTokens, outputTokens, err := s.callBatch(ctx, connection, basePrompt, batch, lanes, first)
		task.InputTokens += inputTokens
		task.OutputTokens += outputTokens
		task.Cost += (float64(inputTokens)*connection.InputPrice + float64(outputTokens)*connection.OutputPrice) / 1_000_000
		if err != nil {
			task.UpdatedAt = formatTime()
			if ctx.Err() != nil {
				task.Error = ""
				task.Status = TaskCanceled
			} else {
				task.Status = TaskFailed
				task.Error = err.Error()
			}
			_ = s.repo.updateTask(context.Background(), task)
			return
		}
		if first {
			lanes = parsed.Lanes
		}
		for sceneID, lane := range parsed.Assignments {
			assignments[sceneID] = lane
		}
		rawParts = append(rawParts, raw)
		task.DoneScenes += len(batch)
		task.UpdatedAt = formatTime()
		_ = s.repo.updateTask(context.Background(), task)
	}
	if ctx.Err() != nil {
		s.finishTask(task, TaskCanceled, "")
		return
	}
	catalog, err := s.scenes.Scenes(context.Background(), bookID)
	if err != nil || signature(catalog.Scenes) != p.signature {
		s.finishTask(task, TaskFailed, "场景或拆解已更新，请重新生成故事板")
		return
	}
	result := boardResult{Lanes: lanes, Scenes: make([]sceneLane, 0, len(catalog.Scenes))}
	fallback := ""
	if len(lanes) > 0 {
		fallback = lanes[0].ID
	}
	for _, scene := range catalog.Scenes {
		lane := assignments[scene.ID]
		if lane == "" {
			lane = fallback
		}
		result.Scenes = append(result.Scenes, sceneLane{ID: scene.ID, Lane: lane})
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		s.finishTask(task, TaskFailed, "故事板结果编码失败")
		return
	}
	task.Status = TaskSucceeded
	task.SourceSHA = p.signature
	task.ResultJSON = string(encoded)
	task.RawResponse = strings.Join(rawParts, "\n\n")
	task.Error = ""
	task.UpdatedAt = formatTime()
	_ = s.repo.updateTask(context.Background(), task)
	_ = s.repo.deleteEdit(context.Background(), bookID)
}

func (s *Service) callBatch(ctx context.Context, connection ai.Connection, basePrompt string,
	batch []sceneLine, lanes []LaneView, first bool) (parsedBatch, string, int, int, error) {
	problems := make([]string, 0)
	inputTokens, outputTokens := 0, 0
	prompt := basePrompt
	lastRaw := ""
	for attempt := 0; attempt <= maxRepairs; attempt++ {
		reply, err := s.ai.Chat(ctx, connection, s.prompts.system(), prompt, ai.MaxOutputTokens, true)
		if err != nil {
			return parsedBatch{}, lastRaw, inputTokens, outputTokens, err
		}
		inputTokens += reply.InputTokens
		outputTokens += reply.OutputTokens
		lastRaw = reply.Content
		var parsed parsedBatch
		if first {
			parsed, problems = validateFirst(reply.Content, batch)
		} else {
			parsed, problems = validateNext(reply.Content, batch, lanes)
		}
		if len(problems) == 0 {
			return parsed, reply.RawBody, inputTokens, outputTokens, nil
		}
		if attempt < maxRepairs {
			prompt = s.prompts.repairUser(basePrompt, reply.Content, problems)
		}
	}
	return parsedBatch{}, lastRaw, inputTokens, outputTokens,
		httpx.New(http.StatusBadGateway, "LANE_INVALID", "剧情线标注校验失败："+summarize(problems))
}

func (s *Service) finishTask(task taskRow, status, message string) {
	task.Status = status
	task.Error = message
	task.UpdatedAt = formatTime()
	_ = s.repo.updateTask(context.Background(), task)
}

func (s *Service) Cancel(ctx context.Context, ownerID, bookID, taskID string) (TaskView, error) {
	if _, err := s.books.Get(ctx, ownerID, bookID); err != nil {
		return TaskView{}, err
	}
	task, found, err := s.repo.findTask(ctx, bookID, taskID)
	if err != nil {
		return TaskView{}, err
	}
	if !found {
		return TaskView{}, httpx.NotFound("NOT_FOUND", "任务不存在")
	}
	if task.Status != TaskRunning {
		return toTaskView(task), nil
	}
	s.mu.Lock()
	cancel := s.cancels[taskID]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	} else {
		task.Status = TaskCanceled
		task.UpdatedAt = formatTime()
		_ = s.repo.updateTask(context.Background(), task)
	}
	return toTaskView(task), nil
}

func (s *Service) Retry(ctx context.Context, ownerID, bookID, taskID, feedback string) (TaskView, error) {
	p, err := s.prepare(ctx, ownerID, bookID)
	if err != nil {
		return TaskView{}, err
	}
	task, found, err := s.repo.findTask(ctx, bookID, taskID)
	if err != nil {
		return TaskView{}, err
	}
	if !found {
		return TaskView{}, httpx.NotFound("NOT_FOUND", "任务不存在")
	}
	if task.Status == TaskRunning {
		return TaskView{}, errTaskRunning
	}
	if task.Status != TaskFailed {
		return TaskView{}, httpx.BadRequest("NO_FAILED_TASK", "没有可重试的失败任务")
	}
	feedback = strings.TrimSpace(feedback)
	if utf8.RuneCountInString(feedback) > maxFeedbackRunes {
		return TaskView{}, httpx.BadRequest("INVALID_INPUT", "反馈不超过 500 字")
	}
	if !p.ready {
		return TaskView{}, httpx.Conflict("ANALYSIS_REQUIRED", p.blockedReason)
	}
	connection, err := s.ai.Connection(ctx, ownerID)
	if err != nil {
		return TaskView{}, err
	}
	task.Status = TaskRunning
	task.TotalScenes = len(p.scenes)
	task.DoneScenes = 0
	task.SourceSHA = ""
	task.ResultJSON = ""
	task.RawResponse = ""
	task.Error = ""
	task.UpdatedAt = formatTime()
	if err := s.repo.updateTask(ctx, task); err != nil {
		return TaskView{}, err
	}
	s.launch(task.ID, bookID, connection, p, feedback, s.previousBoard(ctx, bookID))
	return toTaskView(task), nil
}

func (s *Service) Edit(ctx context.Context, ownerID, bookID string, input EditInput) (View, error) {
	if _, err := s.books.Get(ctx, ownerID, bookID); err != nil {
		return View{}, err
	}
	board, found, err := s.repo.latestBoard(ctx, bookID)
	if err != nil {
		return View{}, err
	}
	if !found {
		return View{}, errNoBoard
	}
	catalog, err := s.scenes.Scenes(ctx, bookID)
	if err != nil {
		return View{}, err
	}
	if len(catalog.Scenes) == 0 {
		return View{}, httpx.Conflict("ANALYSIS_REQUIRED", "尚无生效场景")
	}
	result, err := validateEdit(input, catalog.Scenes)
	if err != nil {
		return View{}, err
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return View{}, err
	}
	if err := s.repo.putEdit(ctx, editRow{
		BookID: bookID, BaseTaskID: board.ID, ResultJSON: string(encoded), EditedAt: formatTime(),
	}, ownerID); err != nil {
		return View{}, err
	}
	return s.View(ctx, ownerID, bookID)
}

func (s *Service) DeleteEdit(ctx context.Context, ownerID, bookID string) (View, error) {
	if _, err := s.books.Get(ctx, ownerID, bookID); err != nil {
		return View{}, err
	}
	if err := s.repo.deleteEdit(ctx, bookID); err != nil {
		return View{}, err
	}
	return s.View(ctx, ownerID, bookID)
}

func validateEdit(input EditInput, scenes []analysis.SceneView) (boardResult, error) {
	if len(input.Lanes) < 1 || len(input.Lanes) > maxLanes {
		return boardResult{}, httpx.BadRequest("INVALID_INPUT", "剧情线需为 1–8 条")
	}
	lanes := make([]LaneView, 0, len(input.Lanes))
	laneIDs := make(map[string]struct{}, len(input.Lanes))
	laneNames := make(map[string]struct{}, len(input.Lanes))
	for _, draft := range input.Lanes {
		id := strings.TrimSpace(draft.ID)
		name := strings.TrimSpace(draft.Name)
		if id == "" || name == "" {
			return boardResult{}, httpx.BadRequest("INVALID_INPUT", "剧情线 id 与名称不能为空")
		}
		if utf8.RuneCountInString(name) > maxLaneNameRunes {
			return boardResult{}, httpx.BadRequest("INVALID_INPUT", "剧情线名称不超过 12 字")
		}
		if _, ok := laneIDs[id]; ok {
			return boardResult{}, httpx.BadRequest("INVALID_INPUT", "剧情线 id 重复")
		}
		if _, ok := laneNames[name]; ok {
			return boardResult{}, httpx.BadRequest("INVALID_INPUT", "剧情线名称重复")
		}
		laneIDs[id] = struct{}{}
		laneNames[name] = struct{}{}
		lanes = append(lanes, LaneView{ID: id, Name: name})
	}

	sceneIDs := make(map[string]struct{}, len(scenes))
	for _, scene := range scenes {
		sceneIDs[scene.ID] = struct{}{}
	}
	assigned := make(map[string]string, len(scenes))
	for _, draft := range input.Assignments {
		sceneID := strings.TrimSpace(draft.SceneID)
		if _, ok := sceneIDs[sceneID]; !ok {
			return boardResult{}, httpx.BadRequest("INVALID_INPUT", "存在未知场景的归属")
		}
		if _, duplicate := assigned[sceneID]; duplicate {
			return boardResult{}, httpx.BadRequest("INVALID_INPUT", "场景归属重复")
		}
		lane := strings.TrimSpace(draft.Lane)
		if _, ok := laneIDs[lane]; !ok {
			return boardResult{}, httpx.BadRequest("INVALID_INPUT", "场景归属引用了不存在的剧情线")
		}
		assigned[sceneID] = lane
	}
	if len(assigned) != len(scenes) {
		return boardResult{}, httpx.BadRequest("INVALID_INPUT", "场景归属必须覆盖全部场景")
	}
	resultScenes := make([]sceneLane, 0, len(scenes))
	for _, scene := range scenes {
		resultScenes = append(resultScenes, sceneLane{ID: scene.ID, Lane: assigned[scene.ID]})
	}

	position := make(map[string]int, len(scenes))
	for i, scene := range scenes {
		position[scene.ID] = i
	}
	groupIDs := make(map[string]struct{}, len(input.Groups))
	groupNames := make(map[string]struct{}, len(input.Groups))
	grouped := make(map[string]struct{})
	groups := make([]GroupView, 0, len(input.Groups))
	for _, draft := range input.Groups {
		id := strings.TrimSpace(draft.ID)
		name := strings.TrimSpace(draft.Name)
		if id == "" || name == "" {
			return boardResult{}, httpx.BadRequest("INVALID_INPUT", "分组 id 与名称不能为空")
		}
		if utf8.RuneCountInString(name) > maxGroupNameRunes {
			return boardResult{}, httpx.BadRequest("INVALID_INPUT", "分组名称不超过 20 字")
		}
		if _, ok := groupIDs[id]; ok {
			return boardResult{}, httpx.BadRequest("INVALID_INPUT", "分组 id 重复")
		}
		if _, ok := groupNames[name]; ok {
			return boardResult{}, httpx.BadRequest("INVALID_INPUT", "分组名称重复")
		}
		if len(draft.SceneIDs) == 0 {
			return boardResult{}, httpx.BadRequest("INVALID_INPUT", "分组不能为空")
		}
		indexes := make([]int, 0, len(draft.SceneIDs))
		members := make([]string, 0, len(draft.SceneIDs))
		memberSet := make(map[string]struct{}, len(draft.SceneIDs))
		for _, raw := range draft.SceneIDs {
			sceneID := strings.TrimSpace(raw)
			index, ok := position[sceneID]
			if !ok {
				return boardResult{}, httpx.BadRequest("INVALID_INPUT", "分组包含未知场景")
			}
			if _, duplicate := memberSet[sceneID]; duplicate {
				return boardResult{}, httpx.BadRequest("INVALID_INPUT", "分组内场景重复")
			}
			if _, used := grouped[sceneID]; used {
				return boardResult{}, httpx.BadRequest("INVALID_INPUT", "场景不能同时属于多个分组")
			}
			memberSet[sceneID] = struct{}{}
			indexes = append(indexes, index)
			members = append(members, sceneID)
		}
		sortIndexes(indexes)
		for i := 1; i < len(indexes); i++ {
			if indexes[i] != indexes[i-1]+1 {
				return boardResult{}, httpx.BadRequest("INVALID_INPUT", "分组只允许连续场景")
			}
		}
		ordered := make([]string, 0, len(members))
		for _, index := range indexes {
			ordered = append(ordered, scenes[index].ID)
		}
		for _, sceneID := range members {
			grouped[sceneID] = struct{}{}
		}
		groupIDs[id] = struct{}{}
		groupNames[name] = struct{}{}
		groups = append(groups, GroupView{ID: id, Name: name, SceneIDs: ordered})
	}
	return boardResult{Lanes: lanes, Scenes: resultScenes, Groups: groups}, nil
}

func sortIndexes(indexes []int) {
	for i := 1; i < len(indexes); i++ {
		for j := i; j > 0 && indexes[j] < indexes[j-1]; j-- {
			indexes[j], indexes[j-1] = indexes[j-1], indexes[j]
		}
	}
}

func formatTime() string {
	return time.Now().UTC().Format(time.RFC3339)
}
