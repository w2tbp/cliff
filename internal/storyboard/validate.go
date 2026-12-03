package storyboard

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

func validateFirst(raw string, batch []sceneLine) (parsedBatch, []string) {
	var output batchOutput
	if err := json.Unmarshal([]byte(raw), &output); err != nil {
		return parsedBatch{}, []string{"输出不是有效 JSON 对象"}
	}
	problems := make([]string, 0)
	warnings := make([]string, 0)

	lanes := make([]LaneView, 0, len(output.Lanes))
	seenIDs := make(map[string]struct{}, len(output.Lanes))
	seenNames := make(map[string]struct{}, len(output.Lanes))
	for i, draft := range output.Lanes {
		id := strings.TrimSpace(draft.ID)
		name := strings.TrimSpace(draft.Name)
		if id == "" {
			problems = append(problems, fmt.Sprintf("第 %d 条剧情线缺少 id", i+1))
			continue
		}
		if name == "" {
			problems = append(problems, fmt.Sprintf("剧情线 %s 缺少名称", id))
			continue
		}
		if _, ok := seenIDs[id]; ok {
			problems = append(problems, fmt.Sprintf("剧情线 id %s 重复", id))
			continue
		}
		if utf8.RuneCountInString(name) > maxLaneNameRunes {
			name = truncateRunes(name, maxLaneNameRunes)
			warnings = append(warnings, fmt.Sprintf("剧情线 %s 名称超长，已截断", id))
		}
		if _, ok := seenNames[name]; ok {
			problems = append(problems, fmt.Sprintf("剧情线名称「%s」重复", name))
			continue
		}
		seenIDs[id] = struct{}{}
		seenNames[name] = struct{}{}
		lanes = append(lanes, LaneView{ID: id, Name: name})
	}
	if len(lanes) == 0 {
		problems = append(problems, "lanes 不能为空")
	}
	if len(lanes) > maxLanes {
		warnings = append(warnings, fmt.Sprintf("剧情线超过 %d 条，已裁剪", maxLanes))
		lanes = lanes[:maxLanes]
	}
	if len(problems) > 0 {
		return parsedBatch{}, problems
	}

	kept := make(map[string]struct{}, len(lanes))
	for _, lane := range lanes {
		kept[lane.ID] = struct{}{}
	}
	assignments, assignmentWarnings, assignmentProblems := collectAssignments(
		output.Assignments, batch, kept, lanes[0].ID)
	warnings = append(warnings, assignmentWarnings...)
	problems = append(problems, assignmentProblems...)
	if len(problems) > 0 {
		return parsedBatch{}, problems
	}
	return parsedBatch{Lanes: lanes, Assignments: assignments, Warnings: warnings}, nil
}

func validateNext(raw string, batch []sceneLine, lanes []LaneView) (parsedBatch, []string) {
	var output batchOutput
	if err := json.Unmarshal([]byte(raw), &output); err != nil {
		return parsedBatch{}, []string{"输出不是有效 JSON 对象"}
	}
	kept := make(map[string]struct{}, len(lanes))
	for _, lane := range lanes {
		kept[lane.ID] = struct{}{}
	}
	assignments, warnings, problems := collectAssignments(output.Assignments, batch, kept, lanes[0].ID)
	if len(problems) > 0 {
		return parsedBatch{}, problems
	}
	return parsedBatch{Lanes: lanes, Assignments: assignments, Warnings: warnings}, nil
}

func collectAssignments(drafts []assignmentDraft, batch []sceneLine,
	laneIDs map[string]struct{}, fallbackLane string) (map[string]string, []string, []string) {
	byIndex := make(map[int]sceneLine, len(batch))
	for _, line := range batch {
		byIndex[line.Index] = line
	}
	assignments := make(map[string]string, len(batch))
	problems := make([]string, 0)
	warnings := make([]string, 0)
	for _, draft := range drafts {
		line, ok := byIndex[draft.SceneIndex]
		if !ok {
			warnings = append(warnings, fmt.Sprintf("S%d 不在本批范围，已忽略", draft.SceneIndex))
			continue
		}
		if _, duplicate := assignments[line.ID]; duplicate {
			problems = append(problems, fmt.Sprintf("S%d 归属重复", draft.SceneIndex))
			continue
		}
		laneID := strings.TrimSpace(draft.LaneID)
		if _, ok := laneIDs[laneID]; !ok {
			warnings = append(warnings, fmt.Sprintf("S%d 使用未知剧情线 %q，已归入 %s", draft.SceneIndex, laneID, fallbackLane))
			laneID = fallbackLane
		}
		assignments[line.ID] = laneID
	}
	missing := make([]string, 0)
	for _, line := range batch {
		if _, ok := assignments[line.ID]; !ok {
			missing = append(missing, fmt.Sprintf("S%d", line.Index))
		}
	}
	if len(missing) > 0 {
		problems = append(problems, "以下场景缺少归属："+summarize(missing))
	}
	return assignments, warnings, problems
}

func summarize(items []string) string {
	const limit = 10
	if len(items) <= limit {
		return strings.Join(items, "、")
	}
	return strings.Join(items[:limit], "、") + fmt.Sprintf(" 等 %d 个", len(items))
}
