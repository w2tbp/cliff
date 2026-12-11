package analysis

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	"cliff/internal/book"
	"cliff/internal/httpx"
	"cliff/internal/manuscript"
	"cliff/internal/store"
)

const (
	promptOverheadTokens   = 900
	outputTokensPerChapter = 5000
	maxRepairs             = 2
	maxFeedbackRunes       = 500
)

var errTaskRunning = httpx.Conflict("TASK_RUNNING", "任务正在运行，请稍后再试")

// AIClient 是分析域对模型网关的依赖；生产实现为 *ai.Service，测试可注入假模型。
type AIClient interface {
	Settings(ctx context.Context, userID string) (ai.ModelSettingsView, error)
	Connection(ctx context.Context, userID string) (ai.Connection, error)
	Chat(ctx context.Context, connection ai.Connection, system, user string, maxTokens int, jsonOutput bool) (ai.Reply, error)
}

type Service struct {
	books      *book.Service
	manuscript *manuscript.Service
	ai         AIClient
	repo       *repository
	prompts    promptBuilder
	mu         sync.Mutex
	cancels    map[string]context.CancelFunc
}

func New(db *store.DB, books *book.Service, manuscriptService *manuscript.Service, aiClient AIClient) *Service {
	return &Service{
		books:      books,
		manuscript: manuscriptService,
		ai:         aiClient,
		repo:       &repository{db: db},
		prompts:    promptBuilder{},
		cancels:    make(map[string]context.CancelFunc),
	}
}

type runOptions struct {
	previousOpen       bool
	previousKnown      bool
	hasPreviousChapter bool
	bypassCache        bool
	feedback           string
	previousResult     string
}

type chapterOutcome struct {
	result       ChapterResult
	raw          string
	cacheKeys    []string
	cached       bool
	attempts     int
	inputTokens  int
	outputTokens int
	cost         float64
	elapsed      time.Duration
}

func (s *Service) Estimate(ctx context.Context, ownerID, bookID string) (EstimateView, error) {
	if _, err := s.books.Get(ctx, ownerID, bookID); err != nil {
		return EstimateView{}, err
	}
	chapters, err := s.manuscript.ListChapters(ctx, bookID)
	if err != nil {
		return EstimateView{}, err
	}
	if len(chapters) == 0 {
		return EstimateView{}, httpx.BadRequest("NO_CHAPTERS", "请先切章后再分析")
	}
	settings, err := s.ai.Settings(ctx, ownerID)
	if err != nil {
		return EstimateView{}, err
	}
	calls := 0
	for _, chapter := range chapters {
		content, err := s.manuscript.ChapterContent(ctx, bookID, chapter.ID)
		if err != nil {
			return EstimateView{}, err
		}
		calls += len(batchRanges(content.Content, splitRuleSegments(content.Content)))
	}
	inputTokens := calls * promptOverheadTokens
	outputTokens := len(chapters) * outputTokensPerChapter
	cost := (float64(inputTokens)*settings.InputPrice + float64(outputTokens)*settings.OutputPrice) / 1_000_000
	return EstimateView{
		Chapters: len(chapters), Calls: calls, InputTokens: inputTokens,
		OutputTokens: outputTokens, Cost: math.Round(cost*10000) / 10000,
	}, nil
}

func (s *Service) Start(ctx context.Context, ownerID, bookID string, budget *float64) (TaskView, error) {
	book, err := s.books.Get(ctx, ownerID, bookID)
	if err != nil {
		return TaskView{}, err
	}
	if budget != nil && (*budget <= 0 || *budget > 10000) {
		return TaskView{}, httpx.BadRequest("INVALID_INPUT", "预算需在 0–10000 元之间")
	}
	chapters, err := s.manuscript.ListChapters(ctx, bookID)
	if err != nil {
		return TaskView{}, err
	}
	if len(chapters) == 0 {
		return TaskView{}, httpx.BadRequest("NO_CHAPTERS", "请先切章后再分析")
	}
	estimate, err := s.Estimate(ctx, ownerID, bookID)
	if err != nil {
		return TaskView{}, err
	}
	if budget != nil && estimate.Cost > *budget {
		return TaskView{}, httpx.BadRequest("BUDGET_EXCEEDED", "预估费用超出预算，请调高预算或减少章节")
	}
	connection, err := s.ai.Connection(ctx, ownerID)
	if err != nil {
		return TaskView{}, err
	}
	now := formatTime()
	task := taskRow{
		ID: uuid.NewString(), BookID: bookID, OwnerID: ownerID, Status: TaskRunning, Model: connection.Model,
		PromptVersion: PromptVersion, Budget: budget, Estimate: estimate.Cost,
		TotalChapters: len(chapters), CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.insertTask(ctx, task); err != nil {
		return TaskView{}, err
	}
	for _, chapter := range chapters {
		row := chapterAnalysisRow{
			ID: uuid.NewString(), TaskID: task.ID, BookID: bookID, ChapterID: chapter.ID,
			ChapterSHA: chapter.ContentSHA, Status: ChapterPending, HistoryJSON: "[]", UpdatedAt: now,
		}
		if err := s.repo.insertChapterAnalysis(ctx, row, ownerID); err != nil {
			return TaskView{}, err
		}
	}
	s.launch(task.ID, bookID, book.Title, chapters, connection, nil)
	return toTaskView(task), nil
}

func (s *Service) launch(taskID, bookID, bookTitle string,
	chapters []manuscript.Chapter, connection ai.Connection, only map[string]struct{}) {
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
		s.runTask(jobCtx, taskID, bookID, bookTitle, chapters, connection, only)
	}()
}

func (s *Service) runTask(ctx context.Context, taskID, bookID, bookTitle string,
	chapters []manuscript.Chapter, connection ai.Connection, only map[string]struct{}) {
	task, found, err := s.repo.findTask(context.Background(), bookID, taskID)
	if err != nil || !found {
		return
	}
	task.Status = TaskRunning
	task.FailedChapters = 0
	task.Error = ""
	task.UpdatedAt = formatTime()
	_ = s.repo.updateTaskProgress(context.Background(), task)

	for index, chapter := range chapters {
		if only != nil {
			if _, ok := only[chapter.ID]; !ok {
				continue
			}
		}
		if ctx.Err() != nil {
			s.finishTask(task, TaskCanceled, "")
			return
		}
		row, found, err := s.repo.findChapterAnalysis(context.Background(), taskID, chapter.ID)
		if err != nil || !found {
			continue
		}
		options := s.chapterOptions(ctx, taskID, bookID, chapters, index)
		row.Status = ChapterRunning
		row.Error = ""
		row.UpdatedAt = formatTime()
		_ = s.repo.updateChapterAnalysis(context.Background(), row, task.OwnerID)

		outcome, runErr := s.runChapter(ctx, bookID, bookTitle, chapter, connection, options)
		if ctx.Err() != nil {
			row.Status = ChapterPending
			row.Error = ""
			row.UpdatedAt = formatTime()
			_ = s.repo.updateChapterAnalysis(context.Background(), row, task.OwnerID)
			task.InputTokens += outcome.inputTokens
			task.OutputTokens += outcome.outputTokens
			task.Cost += (float64(outcome.inputTokens)*connection.InputPrice +
				float64(outcome.outputTokens)*connection.OutputPrice) / 1_000_000
			s.finishTask(task, TaskCanceled, "")
			return
		}
		if runErr != nil {
			row.Status = ChapterFailed
			row.Error = runErr.Error()
			row.Attempts += outcome.attempts
			row.InputTokens += outcome.inputTokens
			row.OutputTokens += outcome.outputTokens
			row.ElapsedMS = outcome.elapsed.Milliseconds()
			row.UpdatedAt = formatTime()
			_ = s.repo.updateChapterAnalysis(context.Background(), row, task.OwnerID)
			task.FailedChapters++
			task.InputTokens += outcome.inputTokens
			task.OutputTokens += outcome.outputTokens
			task.Cost += (float64(outcome.inputTokens)*connection.InputPrice +
				float64(outcome.outputTokens)*connection.OutputPrice) / 1_000_000
			task.UpdatedAt = formatTime()
			_ = s.repo.updateTaskProgress(context.Background(), task)
			continue
		}
		s.storeChapterOutcome(&task, &row, chapter, outcome)
		if err := s.rebuildScenes(context.Background(), task.OwnerID, bookID); err != nil {
			task.Status = TaskFailed
			task.Error = "场景重建失败：" + err.Error()
			task.UpdatedAt = formatTime()
			_ = s.repo.updateTaskProgress(context.Background(), task)
			return
		}
	}
	if task.FailedChapters > 0 {
		task.Status = TaskFailed
		task.Error = fmt.Sprintf("%d 章分析失败，可在任务详情重试", task.FailedChapters)
		task.UpdatedAt = formatTime()
		_ = s.repo.updateTaskProgress(context.Background(), task)
		return
	}
	s.finishTask(task, TaskSucceeded, "")
}

func (s *Service) finishTask(task taskRow, status, message string) {
	task.Status = status
	task.Error = message
	task.UpdatedAt = formatTime()
	_ = s.repo.updateTaskProgress(context.Background(), task)
}

func (s *Service) chapterOptions(ctx context.Context, taskID, bookID string, chapters []manuscript.Chapter, index int) runOptions {
	options := runOptions{hasPreviousChapter: index > 0}
	if index == 0 {
		return options
	}
	previous, found, err := s.repo.findChapterAnalysis(ctx, taskID, chapters[index-1].ID)
	if err != nil || !found {
		return options
	}
	if previous.Status == ChapterSucceeded || previous.Status == ChapterCached {
		options.previousKnown = true
		var result ChapterResult
		if json.Unmarshal([]byte(previous.ResultJSON), &result) == nil && len(result.Scenes) > 0 {
			options.previousOpen = result.Scenes[len(result.Scenes)-1].OpenToNext
		}
	}
	return options
}

func (s *Service) runChapter(ctx context.Context, bookID, bookTitle string, chapter manuscript.Chapter,
	connection ai.Connection, options runOptions) (chapterOutcome, error) {
	started := time.Now()
	outcome := chapterOutcome{}
	content, err := s.manuscript.ChapterContent(ctx, bookID, chapter.ID)
	if err != nil {
		return outcome, err
	}
	text := content.Content
	segments := splitRuleSegments(text)
	batches := batchRanges(text, segments)
	if len(batches) == 0 {
		return outcome, httpx.BadRequest("EMPTY_CHAPTER", "章节没有正文")
	}
	chapterRunes := utf8.RuneCountInString(text)
	chapterResult := ChapterResult{Scenes: make([]SceneResult, 0), Warnings: make([]string, 0)}
	rawParts := make([]string, 0, len(batches))
	allCached := true
	previousOpen := options.previousOpen
	for index, batch := range batches {
		if ctx.Err() != nil {
			return outcome, httpx.New(499, "CANCELED", "任务已取消")
		}
		expectation := bridgeForbidden
		switch {
		case index > 0 && previousOpen:
			expectation = bridgeRequired
		case index > 0:
			expectation = bridgeForbidden
		case options.previousKnown && options.previousOpen:
			expectation = bridgeOptional
		case !options.previousKnown && options.hasPreviousChapter:
			expectation = bridgeOptional
		}
		localText := text[batch.Start:batch.End]
		localRules := localRuleSegments(segments, batch)
		key := cacheKey(localText, expectation, PromptVersion)
		outcome.cacheKeys = append(outcome.cacheKeys, key)
		input := batchPromptInput{
			BookTitle: bookTitle, ChapterTitle: chapter.Title, ChapterPosition: chapter.Position,
			ChapterRunes: chapterRunes, BatchIndex: index + 1, BatchTotal: len(batches),
			PreviousOpen: previousOpen, PreviousKnown: options.previousKnown, Text: localText,
		}
		var batchResult batchResult
		cached := false
		if !options.bypassCache {
			if cachedJSON, hit, err := s.repo.getCache(ctx, key); err == nil && hit {
				if json.Unmarshal([]byte(cachedJSON), &batchResult) == nil && len(batchResult.Scenes) > 0 {
					cached = true
				}
			}
		}
		if !cached {
			allCached = false
			result, raw, inputTokens, outputTokens, attempts, err := s.callBatch(ctx, connection, input, localText,
				localRules, expectation, options)
			outcome.attempts += attempts
			outcome.inputTokens += inputTokens
			outcome.outputTokens += outputTokens
			if err != nil {
				return outcome, err
			}
			batchResult = result
			encoded, _ := json.Marshal(batchResult)
			_ = s.repo.putCache(context.Background(), key, bookID, string(encoded), formatTime())
			rawParts = append(rawParts, raw)
		} else {
			allCached = allCached && true
		}
		for _, warning := range batchResult.Warnings {
			chapterResult.Warnings = append(chapterResult.Warnings, fmt.Sprintf("第 %d 批：%s", index+1, warning))
		}
		for _, scene := range batchResult.Scenes {
			scene.StartOffset += batch.Start
			scene.EndOffset += batch.Start
			if len(chapterResult.Scenes) > 0 && chapterResult.Scenes[len(chapterResult.Scenes)-1].OpenToNext && scene.BridgeFromPrevious {
				last := len(chapterResult.Scenes) - 1
				chapterResult.Scenes[last] = mergeSceneResult(chapterResult.Scenes[last], scene)
			} else {
				chapterResult.Scenes = append(chapterResult.Scenes, scene)
			}
		}
		if len(batchResult.Scenes) > 0 {
			previousOpen = batchResult.Scenes[len(batchResult.Scenes)-1].OpenToNext
		}
	}
	outcome.result = chapterResult
	outcome.cached = allCached
	outcome.raw = strings.Join(rawParts, "\n\n")
	outcome.cost = (float64(outcome.inputTokens)*connection.InputPrice +
		float64(outcome.outputTokens)*connection.OutputPrice) / 1_000_000
	outcome.elapsed = time.Since(started)
	return outcome, nil
}

func (s *Service) callBatch(ctx context.Context, connection ai.Connection, input batchPromptInput,
	text string, rules []ruleSegment, expectation bridgeExpectation, options runOptions) (
	batchResult, string, int, int, int, error) {
	prompt := s.prompts.batchUser(input)
	if options.previousResult != "" {
		prompt = s.prompts.rerunUser(input, options.previousResult, options.feedback)
	}
	var problems []string
	inputTokens, outputTokens, attempts := 0, 0, 0
	var lastRaw string
	for attempt := 0; attempt <= maxRepairs; attempt++ {
		reply, err := s.ai.Chat(ctx, connection, s.prompts.system(), prompt, ai.MaxOutputTokens, true)
		attempts++
		if err != nil {
			return batchResult{}, "", inputTokens, outputTokens, attempts, err
		}
		inputTokens += reply.InputTokens
		outputTokens += reply.OutputTokens
		lastRaw = reply.Content
		result, validationProblems := validateBatch(text, rules, expectation, reply.Content)
		if len(validationProblems) == 0 {
			return result, reply.RawBody, inputTokens, outputTokens, attempts, nil
		}
		problems = validationProblems
		if attempt < maxRepairs {
			prompt = s.prompts.repairUser(input, reply.Content, problems)
		}
	}
	return batchResult{}, lastRaw, inputTokens, outputTokens, attempts,
		httpx.New(http.StatusBadGateway, "SCENE_INVALID", "场景拆解校验失败："+strings.Join(problems, "；"))
}

func (s *Service) storeChapterOutcome(task *taskRow, row *chapterAnalysisRow, chapter manuscript.Chapter, outcome chapterOutcome) {
	encoded, _ := json.Marshal(outcome.result)
	status := ChapterSucceeded
	if outcome.cached {
		status = ChapterCached
	}
	row.ChapterSHA = chapter.ContentSHA
	row.Status = status
	row.Cached = outcome.cached
	row.CacheKey = strings.Join(outcome.cacheKeys, ",")
	row.ResultJSON = string(encoded)
	row.RawResponse = outcome.raw
	row.InputTokens += outcome.inputTokens
	row.OutputTokens += outcome.outputTokens
	row.ElapsedMS = outcome.elapsed.Milliseconds()
	row.Attempts += outcome.attempts
	row.Error = ""
	row.UpdatedAt = formatTime()
	_ = s.repo.updateChapterAnalysis(context.Background(), *row, task.OwnerID)
	task.DoneChapters++
	task.InputTokens += outcome.inputTokens
	task.OutputTokens += outcome.outputTokens
	task.Cost += outcome.cost
	task.UpdatedAt = formatTime()
	_ = s.repo.updateTaskProgress(context.Background(), *task)
}

func localRuleSegments(segments []ruleSegment, batch batchRange) []ruleSegment {
	local := make([]ruleSegment, 0, 4)
	for _, segment := range segments {
		if segment.Start >= batch.Start && segment.End <= batch.End {
			local = append(local, ruleSegment{
				Start: segment.Start - batch.Start, End: segment.End - batch.Start, Strong: segment.Strong,
			})
		}
	}
	return local
}

func cacheKey(text string, expectation bridgeExpectation, version string) string {
	sum := sha256.Sum256([]byte(version + "\n" + expectation.String() + "\n" + text))
	return hex.EncodeToString(sum[:])
}

func (s *Service) Overview(ctx context.Context, ownerID, bookID string) (Overview, error) {
	if _, err := s.books.Get(ctx, ownerID, bookID); err != nil {
		return Overview{}, err
	}
	chapters, err := s.manuscript.ListChapters(ctx, bookID)
	if err != nil {
		return Overview{}, err
	}
	overview := Overview{Chapters: make([]ChapterStatusView, 0, len(chapters))}
	task, found, err := s.repo.latestTask(ctx, bookID)
	if err != nil {
		return Overview{}, err
	}
	taskRows := make(map[string]chapterAnalysisRow)
	if found {
		view := toTaskView(task)
		overview.Task = &view
		rows, err := s.repo.listChapterAnalyses(ctx, task.ID)
		if err != nil {
			return Overview{}, err
		}
		for _, row := range rows {
			taskRows[row.ChapterID] = row
		}
	}
	successful, err := s.repo.latestSuccessfulAnalyses(ctx, bookID)
	if err != nil {
		return Overview{}, err
	}
	latest := make(map[string]chapterAnalysisRow, len(successful))
	for _, row := range successful {
		latest[row.ChapterID] = row
	}
	for _, chapter := range chapters {
		status := ChapterStatusView{
			ChapterID: chapter.ID, Title: chapter.Title, Position: chapter.Position, Status: ChapterPending,
		}
		if row, ok := taskRows[chapter.ID]; ok {
			status.Status = row.Status
			status.Attempts = row.Attempts
			status.Cached = row.Cached
			status.InputTokens = row.InputTokens
			status.OutputTokens = row.OutputTokens
			status.ElapsedMS = row.ElapsedMS
			status.Error = row.Error
			status.UpdatedAt = row.UpdatedAt
		}
		if row, ok := latest[chapter.ID]; ok {
			if row.ChapterSHA == chapter.ContentSHA {
				overview.Analyzed++
			} else {
				overview.Stale++
				status.Stale = true
			}
		} else {
			overview.Unanalyzed++
		}
		overview.Chapters = append(overview.Chapters, status)
	}
	overview.Ready = len(chapters) > 0 && overview.Unanalyzed == 0 && overview.Stale == 0
	return overview, nil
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
		_ = s.repo.updateTaskProgress(context.Background(), task)
	}
	return toTaskView(task), nil
}

func (s *Service) Retry(ctx context.Context, ownerID, bookID, taskID string) (TaskView, error) {
	book, err := s.books.Get(ctx, ownerID, bookID)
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
	rows, err := s.repo.listChapterAnalyses(ctx, taskID)
	if err != nil {
		return TaskView{}, err
	}
	only := make(map[string]struct{})
	for _, row := range rows {
		if row.Status == ChapterFailed {
			only[row.ChapterID] = struct{}{}
			row.Status = ChapterPending
			row.Error = ""
			row.UpdatedAt = formatTime()
			_ = s.repo.updateChapterAnalysis(ctx, row, ownerID)
		}
	}
	if len(only) == 0 {
		return TaskView{}, httpx.BadRequest("NO_FAILED_CHAPTERS", "没有可重试的失败章节")
	}
	chapters, err := s.manuscript.ListChapters(ctx, bookID)
	if err != nil {
		return TaskView{}, err
	}
	connection, err := s.ai.Connection(ctx, ownerID)
	if err != nil {
		return TaskView{}, err
	}
	s.launch(task.ID, bookID, book.Title, chapters, connection, only)
	task.Status = TaskRunning
	task.FailedChapters = 0
	task.Error = ""
	return toTaskView(task), nil
}

func (s *Service) RerunChapter(ctx context.Context, ownerID, bookID, chapterID, feedback string) (TaskView, error) {
	book, err := s.books.Get(ctx, ownerID, bookID)
	if err != nil {
		return TaskView{}, err
	}
	if utf8.RuneCountInString(feedback) > maxFeedbackRunes {
		return TaskView{}, httpx.BadRequest("INVALID_INPUT", "反馈不超过 500 字")
	}
	task, found, err := s.repo.latestTask(ctx, bookID)
	if err != nil {
		return TaskView{}, err
	}
	if !found {
		return TaskView{}, httpx.BadRequest("NO_ANALYSIS", "请先完成一次全书分析")
	}
	if task.Status == TaskRunning {
		return TaskView{}, errTaskRunning
	}
	row, found, err := s.repo.findChapterAnalysis(ctx, task.ID, chapterID)
	if err != nil {
		return TaskView{}, err
	}
	if !found || row.ResultJSON == "" || (row.Status != ChapterSucceeded && row.Status != ChapterCached) {
		return TaskView{}, httpx.BadRequest("NO_ANALYSIS", "该章尚无成功分析")
	}
	chapters, err := s.manuscript.ListChapters(ctx, bookID)
	if err != nil {
		return TaskView{}, err
	}
	chapterIndex := -1
	for i, chapter := range chapters {
		if chapter.ID == chapterID {
			chapterIndex = i
			break
		}
	}
	if chapterIndex < 0 {
		return TaskView{}, httpx.NotFound("NOT_FOUND", "章节不存在")
	}
	connection, err := s.ai.Connection(ctx, ownerID)
	if err != nil {
		return TaskView{}, err
	}
	options := s.chapterOptions(ctx, task.ID, bookID, chapters, chapterIndex)
	options.bypassCache = true
	options.feedback = feedback
	options.previousResult = row.ResultJSON
	outcome, err := s.runChapter(ctx, bookID, book.Title, chapters[chapterIndex], connection, options)
	if err != nil {
		return TaskView{}, err
	}
	history, _ := appendHistory(row.HistoryJSON, historyEntry{
		Feedback: feedback, PreviousResult: row.ResultJSON, PreviousRaw: row.RawResponse, At: formatTime(),
	})
	row.ChapterSHA = chapters[chapterIndex].ContentSHA
	row.Status = ChapterSucceeded
	row.Cached = false
	row.CacheKey = ""
	encoded, _ := json.Marshal(outcome.result)
	row.ResultJSON = string(encoded)
	row.RawResponse = outcome.raw
	row.HistoryJSON = history
	row.InputTokens = outcome.inputTokens
	row.OutputTokens = outcome.outputTokens
	row.ElapsedMS = outcome.elapsed.Milliseconds()
	row.Attempts += outcome.attempts
	row.Error = ""
	row.UpdatedAt = formatTime()
	if err := s.repo.updateChapterAnalysis(ctx, row, ownerID); err != nil {
		return TaskView{}, err
	}
	task.InputTokens += outcome.inputTokens
	task.OutputTokens += outcome.outputTokens
	task.Cost += outcome.cost
	task.UpdatedAt = formatTime()
	_ = s.repo.updateTaskProgress(ctx, task)
	if err := s.rebuildScenes(ctx, ownerID, bookID); err != nil {
		return TaskView{}, err
	}
	return toTaskView(task), nil
}

type historyEntry struct {
	Feedback       string `json:"feedback"`
	PreviousResult string `json:"previousResult"`
	PreviousRaw    string `json:"previousRaw"`
	At             string `json:"at"`
}

func appendHistory(current string, entry historyEntry) (string, error) {
	entries := make([]historyEntry, 0)
	if current != "" {
		_ = json.Unmarshal([]byte(current), &entries)
	}
	entries = append(entries, entry)
	encoded, err := json.Marshal(entries)
	return string(encoded), err
}

func (s *Service) Task(ctx context.Context, ownerID, bookID, taskID string) (TaskView, error) {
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
	return toTaskView(task), nil
}
