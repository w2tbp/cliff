package storyboard

import (
	"fmt"
	"strings"
)

const systemPrompt = `你是资深小说故事板编辑。你的任务是把全书的场景摘要归入若干条剧情线（泳道），让故事结构一目了然。

## 标注规则
1. 剧情线 1–8 条，id 依次为 l1…l8；名称 2–12 字，彼此唯一，能概括一条贯穿情节。
2. 每个场景必须且只能归属一条剧情线；不要遗漏任何场景。
3. 剧情线按全书主线/感情线/暗线/支线等戏剧功能划分，不要按章节或时间平均切分。
4. sceneIndex 使用输入中的场景编号 S1…Sn 的数字部分；laneId 使用输入给出的剧情线 id。
5. 后续批次只输出场景归属，不得新增、删除或改名剧情线。

## 输出
只输出一个 JSON 对象，不要解释、不要 Markdown 代码围栏。格式：
{"lanes":[{"id":"l1","name":"主线"}],"assignments":[{"sceneIndex":1,"laneId":"l1"}]}`

type promptBuilder struct{}

func (p promptBuilder) system() string {
	return systemPrompt
}

func sceneLinesText(lines []sceneLine) string {
	var builder strings.Builder
	for _, line := range lines {
		builder.WriteString("S")
		fmt.Fprintf(&builder, "%d", line.Index)
		if line.FromChapter > 0 {
			if line.ToChapter > line.FromChapter {
				fmt.Fprintf(&builder, "（第%d–%d章）", line.FromChapter, line.ToChapter)
			} else {
				fmt.Fprintf(&builder, "（第%d章）", line.FromChapter)
			}
		}
		builder.WriteString(" 标题：")
		builder.WriteString(line.Title)
		if line.Summary != "" {
			builder.WriteString("；摘要：")
			builder.WriteString(line.Summary)
		}
		if line.Conflict != "" {
			builder.WriteString("；冲突：")
			builder.WriteString(line.Conflict)
		}
		if line.EmotionFrom != "" || line.EmotionTo != "" {
			builder.WriteString("；情感：")
			builder.WriteString(line.EmotionFrom)
			builder.WriteString("→")
			builder.WriteString(line.EmotionTo)
		}
		builder.WriteString("\n")
	}
	return builder.String()
}

func (p promptBuilder) firstUser(bookTitle string, total int, batchIndex, batchTotal int,
	lines []sceneLine, previous, feedback string) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "书籍：《%s》，全书共 %d 个场景。\n本批：第 %d/%d 批，共 %d 个场景。\n",
		bookTitle, total, batchIndex, batchTotal, len(lines))
	builder.WriteString("请划分 1–8 条剧情线，并为本批每个场景给出归属。\n\n")
	builder.WriteString("场景摘要：\n")
	builder.WriteString(sceneLinesText(lines))
	if strings.TrimSpace(feedback) != "" {
		builder.WriteString("\n用户对上一版故事板的反馈：\n")
		builder.WriteString(strings.TrimSpace(feedback))
		builder.WriteString("\n")
	}
	if strings.TrimSpace(previous) != "" {
		builder.WriteString("\n上一版泳道结果（供调整参考）：\n")
		builder.WriteString(previous)
		builder.WriteString("\n")
	}
	return builder.String()
}

func (p promptBuilder) nextUser(bookTitle string, total int, batchIndex, batchTotal int,
	lanes []LaneView, lines []sceneLine, feedback string) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "书籍：《%s》，全书共 %d 个场景。\n本批：第 %d/%d 批，共 %d 个场景。\n",
		bookTitle, total, batchIndex, batchTotal, len(lines))
	builder.WriteString("全书剧情线已确定，请只输出本批场景的归属，不要输出 lanes 定义。\n固定剧情线：\n")
	for _, lane := range lanes {
		builder.WriteString(lane.ID)
		builder.WriteString(" ")
		builder.WriteString(lane.Name)
		builder.WriteString("\n")
	}
	if strings.TrimSpace(feedback) != "" {
		builder.WriteString("\n用户反馈（仍需遵守固定剧情线）：\n")
		builder.WriteString(strings.TrimSpace(feedback))
		builder.WriteString("\n")
	}
	builder.WriteString("\n场景摘要：\n")
	builder.WriteString(sceneLinesText(lines))
	return builder.String()
}

func (p promptBuilder) repairUser(base, previous string, problems []string) string {
	var builder strings.Builder
	builder.WriteString("你上一次的输出未通过服务端校验，请输出修正后的完整 JSON 对象（不要解释）。\n\n校验错误：\n")
	for _, problem := range problems {
		fmt.Fprintf(&builder, "- %s\n", problem)
	}
	builder.WriteString("\n上一次输出：\n")
	builder.WriteString(previous)
	builder.WriteString("\n\n")
	builder.WriteString(base)
	return builder.String()
}
