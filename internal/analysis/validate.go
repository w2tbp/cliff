package analysis

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

type bridgeExpectation int

const (
	bridgeForbidden bridgeExpectation = iota
	bridgeRequired
	bridgeOptional
)

func (b bridgeExpectation) String() string {
	switch b {
	case bridgeRequired:
		return "required"
	case bridgeOptional:
		return "optional"
	default:
		return "forbidden"
	}
}

// validateBatch 校验模型输出并解析锚点为批内偏移；返回的问题明细用于修复提示。
func validateBatch(text string, segments []ruleSegment, expected bridgeExpectation, raw string) (batchResult, []string) {
	var output batchOutput
	if err := json.Unmarshal([]byte(raw), &output); err != nil {
		return batchResult{}, []string{"输出不是有效 JSON 对象"}
	}
	if len(output.Scenes) == 0 {
		return batchResult{}, []string{"scenes 不能为空"}
	}
	problems := make([]string, 0)
	warnings := make([]string, 0)
	for i := range output.Scenes {
		validateDraft(text, i, &output.Scenes[i], &problems)
	}
	if len(problems) > 0 {
		return batchResult{}, problems
	}

	starts := make([]int, len(output.Scenes))
	kept := make([]int, 0, len(output.Scenes))
	droppedInto := make(map[int][]int)
	starts[0] = 0
	kept = append(kept, 0)
	for i := 1; i < len(output.Scenes); i++ {
		draft := &output.Scenes[i]
		anchor := strings.TrimSpace(draft.StartAnchor)
		if anchor == "" {
			return batchResult{}, []string{fmt.Sprintf("第 %d 个场景缺少 startAnchor", i+1)}
		}
		previous := starts[kept[len(kept)-1]]
		offset := strings.Index(text[previous:], anchor)
		if offset >= 0 {
			offset += previous
			if offset == previous {
				return batchResult{}, []string{fmt.Sprintf("第 %d 个场景的锚点与上一场景起点相同", i+1)}
			}
			if insideStrongSegment(segments, offset) {
				return batchResult{}, []string{fmt.Sprintf("第 %d 个场景的锚点落在符号分隔行/小标题内", i+1)}
			}
			starts[i] = offset
			kept = append(kept, i)
			continue
		}
		fallback, ok := nextRuleBoundary(segments, previous)
		if !ok || fallback >= len(text) {
			warnings = append(warnings, fmt.Sprintf("第 %d 个场景锚点未定位，已并入上一场景", i+1))
			droppedInto[len(kept)-1] = append(droppedInto[len(kept)-1], i)
			continue
		}
		warnings = append(warnings, fmt.Sprintf("第 %d 个场景锚点未定位，已回落规则边界", i+1))
		starts[i] = fallback
		kept = append(kept, i)
	}

	scenes := make([]SceneResult, 0, len(kept))
	for position, draftIndex := range kept {
		end := len(text)
		if position+1 < len(kept) {
			end = starts[kept[position+1]]
		}
		if starts[draftIndex] >= end {
			continue
		}
		if strongBoundaryInside(text, segments, starts[draftIndex], end) {
			problems = append(problems, fmt.Sprintf("第 %d 个场景跨越了符号分隔行/小标题边界", draftIndex+1))
			continue
		}
		draft := output.Scenes[draftIndex]
		result := SceneResult{
			SceneAnalysis:      draft.SceneAnalysis,
			StartOffset:        starts[draftIndex],
			EndOffset:          end,
			StartAnchor:        draft.StartAnchor,
			BridgeFromPrevious: draft.BridgeFromPrevious,
			OpenToNext:         draft.OpenToNext,
		}
		for _, droppedIndex := range droppedInto[position] {
			droppedDraft := output.Scenes[droppedIndex]
			result.SceneAnalysis = mergeAnalysis(result.SceneAnalysis, droppedDraft.SceneAnalysis)
			result.OpenToNext = result.OpenToNext || droppedDraft.OpenToNext
		}
		scenes = append(scenes, result)
	}
	if len(problems) > 0 {
		return batchResult{}, problems
	}
	if len(scenes) == 0 {
		return batchResult{}, []string{"没有产生有效场景"}
	}

	for i := range output.Scenes {
		if output.Scenes[i].BridgeFromPrevious && i != 0 {
			problems = append(problems, fmt.Sprintf("第 %d 个场景不允许标记 bridgeFromPrevious（仅本批第一个场景可用）", i+1))
		}
		if output.Scenes[i].OpenToNext && i != len(output.Scenes)-1 {
			problems = append(problems, fmt.Sprintf("第 %d 个场景不允许标记 openToNext（仅本批最后一个场景可用）", i+1))
		}
	}
	if len(problems) > 0 {
		return batchResult{}, problems
	}
	firstBridges := scenes[0].BridgeFromPrevious
	switch expected {
	case bridgeRequired:
		if !firstBridges {
			problems = append(problems, "上一部分以悬空结束，本批第一个场景必须标记 bridgeFromPrevious=true")
		}
	case bridgeForbidden:
		if firstBridges {
			problems = append(problems, "上一部分未悬空，本批第一个场景不得标记 bridgeFromPrevious")
		}
	}
	if len(problems) > 0 {
		return batchResult{}, problems
	}
	if expected == bridgeOptional && !firstBridges {
		warnings = append(warnings, "上一章场景标记悬空但本章未承上，悬空场景保持独立")
	}
	return batchResult{Scenes: scenes, Warnings: warnings}, nil
}

func validateDraft(text string, index int, draft *sceneDraft, problems *[]string) {
	prefix := fmt.Sprintf("第 %d 个场景", index+1)
	draft.Title = strings.TrimSpace(draft.Title)
	draft.Summary = strings.TrimSpace(draft.Summary)
	draft.Viewpoint = strings.TrimSpace(draft.Viewpoint)
	if draft.Title == "" || utf8.RuneCountInString(draft.Title) > 20 {
		*problems = append(*problems, prefix+"的 title 需为 1–20 字")
	}
	if _, ok := sceneTypes[draft.Type]; !ok {
		*problems = append(*problems, prefix+"的 type 不在允许的枚举内")
	}
	if draft.Summary == "" || utf8.RuneCountInString(draft.Summary) > 200 {
		*problems = append(*problems, prefix+"的 summary 需为 1–200 字")
	}
	if _, ok := sceneFunctions[draft.Function]; !ok {
		*problems = append(*problems, prefix+"的 function 不在允许的枚举内")
	}
	if draft.Viewpoint == "" || utf8.RuneCountInString(draft.Viewpoint) > 40 {
		*problems = append(*problems, prefix+"的 viewpoint 需为 1–40 字")
	}
	if len(draft.Events) < 3 || len(draft.Events) > 8 {
		*problems = append(*problems, prefix+"的 events 需为 3–8 条")
	}
	for i := range draft.Events {
		event := &draft.Events[i]
		event.Content = strings.TrimSpace(event.Content)
		if event.Content == "" {
			*problems = append(*problems, fmt.Sprintf("%s第 %d 条事件缺少 content", prefix, i+1))
		}
		switch event.ClaimType {
		case claimFact, claimInference, claimEvaluation:
		default:
			*problems = append(*problems, fmt.Sprintf("%s第 %d 条事件的 claimType 非法", prefix, i+1))
		}
		validateQuote(text, prefix+"事件证据", &event.Quote, problems)
	}
	for i := range draft.Characters {
		character := &draft.Characters[i]
		character.Name = strings.TrimSpace(character.Name)
		if character.Name == "" {
			*problems = append(*problems, fmt.Sprintf("%s第 %d 个人物缺少 name", prefix, i+1))
		}
		validateQuote(text, prefix+"人物证据", &character.Quote, problems)
	}
	if draft.Conflict != nil {
		trimmed := strings.TrimSpace(*draft.Conflict)
		if utf8.RuneCountInString(trimmed) > 300 {
			*problems = append(*problems, prefix+"的 conflict 不超过 300 字")
		}
		draft.Conflict = &trimmed
	}
	if draft.Emotion.From == "" || draft.Emotion.To == "" || draft.Emotion.Trigger == "" {
		*problems = append(*problems, prefix+"的 emotion 需包含 from/to/trigger")
	}
	if draft.Hook != nil {
		draft.Hook.Content = strings.TrimSpace(draft.Hook.Content)
		if draft.Hook.Content == "" || utf8.RuneCountInString(draft.Hook.Content) > 200 {
			*problems = append(*problems, prefix+"的 hook.content 需为 1–200 字")
		}
		if draft.Hook.Strength < 1 || draft.Hook.Strength > 5 {
			*problems = append(*problems, prefix+"的 hook.strength 需在 1–5")
		}
	}
}

func validateQuote(text, label string, quote **string, problems *[]string) {
	if *quote == nil {
		return
	}
	value := strings.TrimSpace(**quote)
	if value == "" {
		*quote = nil
		return
	}
	if utf8.RuneCountInString(value) > maxAnchorRunes {
		*problems = append(*problems, label+"超过 50 字")
		return
	}
	if strings.ContainsAny(value, "\r\n") {
		*problems = append(*problems, label+"不得跨行")
		return
	}
	if !strings.Contains(text, value) {
		*problems = append(*problems, label+"未在正文中逐字出现")
		return
	}
	*quote = &value
}

// mergeAnalysis 在锚点降级或跨章合并时确定性合并两段拆解。
func mergeAnalysis(first, second SceneAnalysis) SceneAnalysis {
	merged := first
	merged.Events = append(append([]Event{}, first.Events...), second.Events...)
	if len(merged.Events) > 8 {
		merged.Events = merged.Events[:8]
	}
	seen := make(map[string]struct{}, len(first.Characters))
	merged.Characters = append([]Character{}, first.Characters...)
	for _, character := range first.Characters {
		seen[character.Name] = struct{}{}
	}
	for _, character := range second.Characters {
		if _, ok := seen[character.Name]; ok {
			continue
		}
		merged.Characters = append(merged.Characters, character)
	}
	if merged.Conflict == nil {
		merged.Conflict = second.Conflict
	}
	merged.Emotion.To = second.Emotion.To
	merged.Emotion.Trigger = second.Emotion.Trigger
	if second.Hook != nil {
		merged.Hook = second.Hook
	}
	return merged
}

func mergeSceneResult(first, second SceneResult) SceneResult {
	first.SceneAnalysis = mergeAnalysis(first.SceneAnalysis, second.SceneAnalysis)
	first.EndOffset = second.EndOffset
	first.OpenToNext = second.OpenToNext
	return first
}
