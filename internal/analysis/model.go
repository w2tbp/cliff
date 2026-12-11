package analysis

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"cliff/internal/httpx"
)

const (
	PromptVersion = "scene-v1"

	TaskRunning   = "RUNNING"
	TaskSucceeded = "SUCCEEDED"
	TaskFailed    = "FAILED"
	TaskCanceled  = "CANCELED"

	ChapterPending   = "PENDING"
	ChapterRunning   = "RUNNING"
	ChapterSucceeded = "SUCCEEDED"
	ChapterFailed    = "FAILED"
	ChapterCached    = "CACHED"

	typeNormal    = "normal"
	typeFlashback = "flashback"
	typeDream     = "dream"
	typeLetter    = "letter"
	typeRetelling = "retelling"
	typeEmbedded  = "embedded"

	claimFact       = "fact"
	claimInference  = "inference"
	claimEvaluation = "evaluation"
)

var (
	sceneTypes     = map[string]struct{}{typeNormal: {}, typeFlashback: {}, typeDream: {}, typeLetter: {}, typeRetelling: {}, typeEmbedded: {}}
	sceneFunctions = map[string]struct{}{"铺垫": {}, "推进": {}, "转折": {}, "高潮": {}, "收束": {}, "过渡": {}}
)

type TaskView struct {
	ID             string   `json:"id"`
	Status         string   `json:"status"`
	Model          string   `json:"model"`
	PromptVersion  string   `json:"promptVersion"`
	Budget         *float64 `json:"budget"`
	Estimate       float64  `json:"estimate"`
	TotalChapters  int      `json:"totalChapters"`
	DoneChapters   int      `json:"doneChapters"`
	FailedChapters int      `json:"failedChapters"`
	InputTokens    int      `json:"inputTokens"`
	OutputTokens   int      `json:"outputTokens"`
	Cost           float64  `json:"cost"`
	Error          string   `json:"error"`
	CreatedAt      string   `json:"createdAt"`
	UpdatedAt      string   `json:"updatedAt"`
}

type ChapterStatusView struct {
	ChapterID    string `json:"chapterId"`
	Title        string `json:"title"`
	Position     int    `json:"position"`
	Status       string `json:"status"`
	Attempts     int    `json:"attempts"`
	Cached       bool   `json:"cached"`
	InputTokens  int    `json:"inputTokens"`
	OutputTokens int    `json:"outputTokens"`
	ElapsedMS    int64  `json:"elapsedMs"`
	Error        string `json:"error"`
	Stale        bool   `json:"stale"`
	UpdatedAt    string `json:"updatedAt"`
}

type Overview struct {
	Task       *TaskView           `json:"task"`
	Chapters   []ChapterStatusView `json:"chapters"`
	Ready      bool                `json:"ready"`
	Analyzed   int                 `json:"analyzed"`
	Unanalyzed int                 `json:"unanalyzed"`
	Stale      int                 `json:"stale"`
}

type EstimateView struct {
	Chapters     int     `json:"chapters"`
	Calls        int     `json:"calls"`
	InputTokens  int     `json:"inputTokens"`
	OutputTokens int     `json:"outputTokens"`
	Cost         float64 `json:"cost"`
}

type Event struct {
	Content   string  `json:"content"`
	ClaimType string  `json:"claimType"`
	Quote     *string `json:"quote"`
}

type Character struct {
	Name  string  `json:"name"`
	Note  string  `json:"note"`
	Quote *string `json:"quote"`
}

type Emotion struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Trigger string `json:"trigger"`
}

type Hook struct {
	Content  string `json:"content"`
	Strength int    `json:"strength"`
}

// SceneAnalysis 是 scene-v1 的单场景拆解；quote、边界与 type 为只读字段。
type SceneAnalysis struct {
	Title      string      `json:"title"`
	Type       string      `json:"type"`
	Summary    string      `json:"summary"`
	Function   string      `json:"function"`
	Viewpoint  string      `json:"viewpoint"`
	Events     []Event     `json:"events"`
	Characters []Character `json:"characters"`
	Conflict   *string     `json:"conflict"`
	Emotion    Emotion     `json:"emotion"`
	Hook       *Hook       `json:"hook"`
}

type SceneResult struct {
	SceneAnalysis
	StartOffset        int    `json:"startOffset"`
	EndOffset          int    `json:"endOffset"`
	StartAnchor        string `json:"startAnchor,omitempty"`
	BridgeFromPrevious bool   `json:"bridgeFromPrevious"`
	OpenToNext         bool   `json:"openToNext"`
}

type ChapterResult struct {
	Scenes   []SceneResult `json:"scenes"`
	Warnings []string      `json:"warnings,omitempty"`
}

type Segment struct {
	ChapterID   string `json:"chapterId"`
	StartOffset int    `json:"startOffset"`
	EndOffset   int    `json:"endOffset"`
}

type SegmentView struct {
	ChapterID    string `json:"chapterId"`
	ChapterTitle string `json:"chapterTitle"`
	Position     int    `json:"position"`
	StartOffset  int    `json:"startOffset"`
	EndOffset    int    `json:"endOffset"`
	CharCount    int    `json:"charCount"`
	Linked       bool   `json:"linked"`
}

type SceneView struct {
	ID        string        `json:"id"`
	Ordinal   int           `json:"ordinal"`
	Type      string        `json:"type"`
	Segments  []SegmentView `json:"segments"`
	Analysis  SceneAnalysis `json:"analysis"`
	Edited    bool          `json:"edited"`
	EditStale bool          `json:"editStale"`
	SourceSHA string        `json:"sourceSha"`
}

// sceneDraft 是模型输出的单场景，边界以原文锚点句表达，偏移由服务端解析。
type sceneDraft struct {
	StartAnchor        string `json:"startAnchor"`
	BridgeFromPrevious bool   `json:"bridgeFromPrevious"`
	OpenToNext         bool   `json:"openToNext"`
	SceneAnalysis
}

type batchOutput struct {
	Scenes []sceneDraft `json:"scenes"`
}

type batchResult struct {
	Scenes   []SceneResult `json:"scenes"`
	Warnings []string      `json:"warnings"`
}

type taskRow struct {
	ID             string
	BookID         string
	OwnerID        string
	Status         string
	Model          string
	PromptVersion  string
	Budget         *float64
	Estimate       float64
	TotalChapters  int
	DoneChapters   int
	FailedChapters int
	InputTokens    int
	OutputTokens   int
	Cost           float64
	Error          string
	CreatedAt      string
	UpdatedAt      string
}

type chapterAnalysisRow struct {
	ID           string
	TaskID       string
	BookID       string
	ChapterID    string
	ChapterSHA   string
	Status       string
	Attempts     int
	Cached       bool
	CacheKey     string
	ResultJSON   string
	RawResponse  string
	HistoryJSON  string
	InputTokens  int
	OutputTokens int
	ElapsedMS    int64
	Error        string
	UpdatedAt    string
}

type sceneRow struct {
	ID           string
	BookID       string
	Ordinal      int
	Title        string
	Type         string
	SegmentsJSON string
	AnalysisJSON string
	SourceSHA    string
	CreatedAt    string
}

// SceneOverrides 是人工文本校正；nil 字段表示不修改，Conflict/Hook 支持显式置空。
type SceneOverrides struct {
	Title      *string             `json:"title"`
	Summary    *string             `json:"summary"`
	Function   *string             `json:"function"`
	Conflict   nullableString      `json:"conflict"`
	Emotion    *Emotion            `json:"emotion"`
	Hook       nullableHook        `json:"hook"`
	Events     []EventOverride     `json:"events"`
	Characters []CharacterOverride `json:"characters"`
}

type EventOverride struct {
	Content *string `json:"content"`
}

type CharacterOverride struct {
	Note *string `json:"note"`
}

type nullableString struct {
	Set   bool
	Value *string
}

func (n *nullableString) UnmarshalJSON(data []byte) error {
	n.Set = true
	if string(data) == "null" {
		n.Value = nil
		return nil
	}
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	n.Value = &value
	return nil
}

func (n nullableString) MarshalJSON() ([]byte, error) {
	if !n.Set {
		return []byte("null"), nil
	}
	return json.Marshal(n.Value)
}

type nullableHook struct {
	Set   bool
	Value *Hook
}

func (n *nullableHook) UnmarshalJSON(data []byte) error {
	n.Set = true
	if string(data) == "null" {
		n.Value = nil
		return nil
	}
	var hook Hook
	if err := json.Unmarshal(data, &hook); err != nil {
		return err
	}
	n.Value = &hook
	return nil
}

func (n nullableHook) MarshalJSON() ([]byte, error) {
	if !n.Set {
		return []byte("null"), nil
	}
	return json.Marshal(n.Value)
}

func (o SceneOverrides) MarshalJSON() ([]byte, error) {
	fields := make(map[string]any)
	if o.Title != nil {
		fields["title"] = o.Title
	}
	if o.Summary != nil {
		fields["summary"] = o.Summary
	}
	if o.Function != nil {
		fields["function"] = o.Function
	}
	if o.Conflict.Set {
		fields["conflict"] = o.Conflict.Value
	}
	if o.Emotion != nil {
		fields["emotion"] = o.Emotion
	}
	if o.Hook.Set {
		fields["hook"] = o.Hook.Value
	}
	if o.Events != nil {
		fields["events"] = o.Events
	}
	if o.Characters != nil {
		fields["characters"] = o.Characters
	}
	return json.Marshal(fields)
}

func (o SceneOverrides) validate() error {
	if o.Title != nil {
		if utf8.RuneCountInString(strings.TrimSpace(*o.Title)) == 0 || utf8.RuneCountInString(*o.Title) > 20 {
			return httpx.BadRequest("INVALID_INPUT", "场景标题需为 1–20 字")
		}
	}
	if o.Summary != nil && utf8.RuneCountInString(*o.Summary) > 200 {
		return httpx.BadRequest("INVALID_INPUT", "摘要不超过 200 字")
	}
	if o.Function != nil {
		if _, ok := sceneFunctions[*o.Function]; !ok {
			return httpx.BadRequest("INVALID_INPUT", "function 不在允许的枚举内")
		}
	}
	if o.Conflict.Set && o.Conflict.Value != nil && utf8.RuneCountInString(*o.Conflict.Value) > 300 {
		return httpx.BadRequest("INVALID_INPUT", "冲突描述不超过 300 字")
	}
	if o.Emotion != nil {
		if utf8.RuneCountInString(o.Emotion.Trigger) > 200 {
			return httpx.BadRequest("INVALID_INPUT", "情感触发点不超过 200 字")
		}
	}
	if o.Hook.Set && o.Hook.Value != nil {
		if utf8.RuneCountInString(o.Hook.Value.Content) > 200 {
			return httpx.BadRequest("INVALID_INPUT", "钩子描述不超过 200 字")
		}
		if o.Hook.Value.Strength < 1 || o.Hook.Value.Strength > 5 {
			return httpx.BadRequest("INVALID_INPUT", "钩子强度需在 1–5")
		}
	}
	for i, event := range o.Events {
		if event.Content == nil {
			continue
		}
		if utf8.RuneCountInString(*event.Content) == 0 {
			return httpx.BadRequest("INVALID_INPUT", fmt.Sprintf("第 %d 条事件内容不能为空", i+1))
		}
	}
	return nil
}

func (a SceneAnalysis) applyOverrides(o SceneOverrides) SceneAnalysis {
	if o.Title != nil {
		a.Title = strings.TrimSpace(*o.Title)
	}
	if o.Summary != nil {
		a.Summary = *o.Summary
	}
	if o.Function != nil {
		a.Function = *o.Function
	}
	if o.Conflict.Set {
		a.Conflict = o.Conflict.Value
	}
	if o.Emotion != nil {
		a.Emotion = *o.Emotion
	}
	if o.Hook.Set {
		a.Hook = o.Hook.Value
	}
	for i, override := range o.Events {
		if i < len(a.Events) && override.Content != nil {
			a.Events[i].Content = *override.Content
		}
	}
	for i, override := range o.Characters {
		if i < len(a.Characters) && override.Note != nil {
			a.Characters[i].Note = *override.Note
		}
	}
	return a
}

func toTaskView(row taskRow) TaskView {
	return TaskView{
		ID: row.ID, Status: row.Status, Model: row.Model, PromptVersion: row.PromptVersion,
		Budget: row.Budget, Estimate: row.Estimate, TotalChapters: row.TotalChapters,
		DoneChapters: row.DoneChapters, FailedChapters: row.FailedChapters,
		InputTokens: row.InputTokens, OutputTokens: row.OutputTokens, Cost: row.Cost,
		Error: row.Error, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}
