package storyboard

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"cliff/internal/analysis"
)

const (
	PromptVersion = "storyboard-lane-v1"

	TaskRunning   = "RUNNING"
	TaskSucceeded = "SUCCEEDED"
	TaskFailed    = "FAILED"
	TaskCanceled  = "CANCELED"

	maxLanes           = 8
	maxLaneNameRunes   = 12
	maxGroupNameRunes  = 20
	batchScenes        = 800
	batchInputRunes    = 30000
	promptOverhead     = 900
	tokensPerScene     = 60
	minOutputTokens    = 2000
	maxRepairs         = 2
	maxFeedbackRunes   = 500
	sceneSummaryRunes  = 80
	sceneConflictRunes = 40
)

type TaskView struct {
	ID            string   `json:"id"`
	Status        string   `json:"status"`
	Model         string   `json:"model"`
	PromptVersion string   `json:"promptVersion"`
	Budget        *float64 `json:"budget"`
	Estimate      float64  `json:"estimate"`
	TotalScenes   int      `json:"totalScenes"`
	DoneScenes    int      `json:"doneScenes"`
	InputTokens   int      `json:"inputTokens"`
	OutputTokens  int      `json:"outputTokens"`
	Cost          float64  `json:"cost"`
	Error         string   `json:"error"`
	CreatedAt     string   `json:"createdAt"`
	UpdatedAt     string   `json:"updatedAt"`
}

type EstimateView struct {
	SceneCount   int     `json:"sceneCount"`
	Calls        int     `json:"calls"`
	InputTokens  int     `json:"inputTokens"`
	OutputTokens int     `json:"outputTokens"`
	Cost         float64 `json:"cost"`
}

type View struct {
	Task             *TaskView  `json:"task"`
	Board            *BoardView `json:"board"`
	Ready            bool       `json:"ready"`
	TotalChapters    int        `json:"totalChapters"`
	AnalyzedChapters int        `json:"analyzedChapters"`
	SceneCount       int        `json:"sceneCount"`
	MissingAnalyses  int        `json:"missingAnalyses"`
	StaleAnalyses    int        `json:"staleAnalyses"`
	BlockedReason    string     `json:"blockedReason"`
}

type LaneView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type GroupView struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	SceneIDs []string `json:"sceneIds"`
}

type BoardView struct {
	TaskID      string       `json:"taskId"`
	GeneratedAt string       `json:"generatedAt"`
	Model       string       `json:"model"`
	Stale       bool         `json:"stale"`
	EditedAt    *string      `json:"editedAt"`
	Lanes       []LaneView   `json:"lanes"`
	Scenes      []BoardScene `json:"scenes"`
	Groups      []GroupView  `json:"groups"`
}

type BoardScene struct {
	ID             string           `json:"id"`
	Ordinal        int              `json:"ordinal"`
	Title          string           `json:"title"`
	Type           string           `json:"type"`
	FromChapter    int              `json:"fromChapter"`
	ToChapter      int              `json:"toChapter"`
	FirstChapterID string           `json:"firstChapterId,omitempty"`
	Conflict       *string          `json:"conflict"`
	Emotion        analysis.Emotion `json:"emotion"`
	Lane           string           `json:"lane"`
	GroupID        string           `json:"groupId,omitempty"`
}

// EditInput 是故事板校正的请求体；assignments 必须覆盖当前全部场景。
type EditInput struct {
	Lanes       []LaneEdit       `json:"lanes"`
	Assignments []AssignmentEdit `json:"assignments"`
	Groups      []GroupEdit      `json:"groups"`
}

type LaneEdit struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type AssignmentEdit struct {
	SceneID string `json:"sceneId"`
	Lane    string `json:"lane"`
}

type GroupEdit struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	SceneIDs []string `json:"sceneIds"`
}

type taskRow struct {
	ID            string
	BookID        string
	OwnerID       string
	Status        string
	Model         string
	PromptVersion string
	Budget        *float64
	Estimate      float64
	TotalScenes   int
	DoneScenes    int
	InputTokens   int
	OutputTokens  int
	Cost          float64
	SourceSHA     string
	ResultJSON    string
	RawResponse   string
	Error         string
	CreatedAt     string
	UpdatedAt     string
}

// boardResult 是生成层与校正层共用的存储结构。
type boardResult struct {
	Lanes  []LaneView  `json:"lanes"`
	Scenes []sceneLane `json:"scenes"`
	Groups []GroupView `json:"groups,omitempty"`
}

type sceneLane struct {
	ID   string `json:"id"`
	Lane string `json:"lane"`
}

type editRow struct {
	BookID     string
	BaseTaskID string
	ResultJSON string
	EditedAt   string
}

type laneDraft struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type assignmentDraft struct {
	SceneIndex int    `json:"sceneIndex"`
	LaneID     string `json:"laneId"`
}

type batchOutput struct {
	Lanes       []laneDraft       `json:"lanes"`
	Assignments []assignmentDraft `json:"assignments"`
}

type parsedBatch struct {
	Lanes       []LaneView
	Assignments map[string]string
	Warnings    []string
}

type sceneLine struct {
	Index       int
	ID          string
	FromChapter int
	ToChapter   int
	Title       string
	Summary     string
	Conflict    string
	EmotionFrom string
	EmotionTo   string
}

func toTaskView(row taskRow) TaskView {
	return TaskView{
		ID: row.ID, Status: row.Status, Model: row.Model, PromptVersion: row.PromptVersion,
		Budget: row.Budget, Estimate: row.Estimate, TotalScenes: row.TotalScenes,
		DoneScenes: row.DoneScenes, InputTokens: row.InputTokens, OutputTokens: row.OutputTokens,
		Cost: row.Cost, Error: row.Error, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func sceneLines(scenes []analysis.SceneView) []sceneLine {
	lines := make([]sceneLine, 0, len(scenes))
	for i, scene := range scenes {
		from, to := chapterRange(scene)
		line := sceneLine{
			Index: i + 1, ID: scene.ID, FromChapter: from, ToChapter: to,
			Title:       truncateRunes(scene.Analysis.Title, sceneSummaryRunes),
			Summary:     truncateRunes(strings.TrimSpace(scene.Analysis.Summary), sceneSummaryRunes),
			EmotionFrom: truncateRunes(scene.Analysis.Emotion.From, 12),
			EmotionTo:   truncateRunes(scene.Analysis.Emotion.To, 12),
		}
		if scene.Analysis.Conflict != nil {
			line.Conflict = truncateRunes(strings.TrimSpace(*scene.Analysis.Conflict), sceneConflictRunes)
		}
		lines = append(lines, line)
	}
	return lines
}

func lineRunes(line sceneLine) int {
	return utf8.RuneCountInString(line.Title) + utf8.RuneCountInString(line.Summary) +
		utf8.RuneCountInString(line.Conflict) + utf8.RuneCountInString(line.EmotionFrom) +
		utf8.RuneCountInString(line.EmotionTo) + 24
}

// batchLines 同时受场景数与输入字数约束，避免长摘要批次超出上下文。
func batchLines(lines []sceneLine) [][]sceneLine {
	batches := make([][]sceneLine, 0)
	start := 0
	runes := 0
	for index, line := range lines {
		if index > start && (index-start >= batchScenes || runes+lineRunes(line) > batchInputRunes) {
			batches = append(batches, lines[start:index])
			start = index
			runes = 0
		}
		runes += lineRunes(line)
	}
	if start < len(lines) {
		batches = append(batches, lines[start:])
	}
	return batches
}

func chapterRange(scene analysis.SceneView) (int, int) {
	from, to := 0, 0
	for _, segment := range scene.Segments {
		if !segment.Linked || segment.Position <= 0 {
			continue
		}
		if from == 0 || segment.Position < from {
			from = segment.Position
		}
		if segment.Position > to {
			to = segment.Position
		}
	}
	return from, to
}

func firstChapterID(scene analysis.SceneView) string {
	first := ""
	position := 0
	for _, segment := range scene.Segments {
		if !segment.Linked || segment.Position <= 0 {
			continue
		}
		if position == 0 || segment.Position < position {
			position = segment.Position
			first = segment.ChapterID
		}
	}
	return first
}

func signature(scenes []analysis.SceneView) string {
	type item struct {
		ID       string                 `json:"id"`
		Ordinal  int                    `json:"ordinal"`
		Source   string                 `json:"sourceSha"`
		Analysis analysis.SceneAnalysis `json:"analysis"`
	}
	items := make([]item, 0, len(scenes))
	for _, scene := range scenes {
		items = append(items, item{
			ID: scene.ID, Ordinal: scene.Ordinal, Source: scene.SourceSHA, Analysis: scene.Analysis,
		})
	}
	payload, _ := json.Marshal(items)
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

func truncateRunes(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit])
}
