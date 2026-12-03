package analysis

import (
	"fmt"
	"strings"
)

const systemPrompt = `你是资深小说拆书编辑。你的任务是把给定小说章节正文拆分为场景，并为每个场景输出结构化拆解。

## 场景定义
场景 = 时空连续 + 戏剧单元完整：同一时间地点的一组连续动作与对话，有可识别的进入/退出、目标与转折。
转场、子节拍不占场景编号，并入相邻场景；少于 300 字且无转折/冲突/信息增量的弱场景应并入相邻场景。

## 切分规则（必须遵守）
1. 整行仅符号的分隔行（如 ***、---、※※※）与章内小标题（短行、无句末标点、两侧空行）是绝对边界，场景不得跨越。
2. 空行是默认边界；同一时空的连续叙述不要仅因换段就拆分。
3. 在规则段内部细分场景时，用 startAnchor 给出该场景起始的原文锚点句：必须逐字复制正文中的连续短句（≤50 字、单行），且在该批正文中尽量唯一。
4. 第一个场景不要输出 startAnchor（本批从正文开头开始）；其余场景必须输出 startAnchor。
5. 场景必须连续铺满本批正文，不重叠、不留空。

## 接续标记
- bridgeFromPrevious：仅本批第一个场景可用；当上一部分/上一章以悬空结束时必须为 true，并与其合并。
- openToNext：仅本批最后一个场景可用；当场景在本批结束后仍未完结、需要下一部分/下一章延续时为 true。
- 两标记必须严格互补：上一部分悬空结束则本批首场景必须承上；上一部分未悬空则本批首场景不得承上。

## 输出
只输出一个 JSON 对象，不要解释、不要 Markdown 代码围栏。格式：
{
  "scenes": [
    {
      "startAnchor": "（第一个场景省略；其余必填，原文逐字）",
      "bridgeFromPrevious": false,
      "openToNext": false,
      "title": "≤20 字",
      "type": "normal|flashback|dream|letter|retelling|embedded",
      "summary": "≤200 字",
      "function": "铺垫|推进|转折|高潮|收束|过渡",
      "viewpoint": "视角人物或叙述视角",
      "events": [
        {"content": "事件描述", "claimType": "fact|inference|evaluation", "quote": "原文逐字证据或 null"}
      ],
      "characters": [
        {"name": "人物名", "note": "作用/状态", "quote": "原文逐字证据或 null"}
      ],
      "conflict": "核心冲突或 null",
      "emotion": {"from": "起始情绪", "to": "落点情绪", "trigger": "触发点"},
      "hook": {"content": "钩子描述", "strength": 1}
    }
  ]
}

## 字段约束
- events 每条 3–8 条；claimType：fact=原文可直接确认，inference=意图/因果推断，evaluation=主观评价；推断不得标为 fact。
- characters 可为空数组；quote 必须原文逐字连续出现且 ≤50 字，无证据时置 null，不得改写或拼接。
- conflict 可为 null；hook 可为 null，strength 为 1–5 的整数。
- 不得虚构正文不存在的人物、事件、地点；描述用中文。`

type promptBuilder struct{}

func (p promptBuilder) system() string {
	return systemPrompt
}

type batchPromptInput struct {
	BookTitle       string
	ChapterTitle    string
	ChapterPosition int
	ChapterRunes    int
	BatchIndex      int
	BatchTotal      int
	PreviousOpen    bool
	PreviousKnown   bool
	Text            string
}

func (p promptBuilder) batchUser(input batchPromptInput) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "书籍：《%s》\n章节：第 %d 章《%s》，全章约 %d 字\n本批：第 %d/%d 批\n",
		input.BookTitle, input.ChapterPosition, input.ChapterTitle, input.ChapterRunes, input.BatchIndex, input.BatchTotal)
	if input.BatchIndex == 1 {
		if input.PreviousKnown && input.PreviousOpen {
			builder.WriteString("接续要求：上一章末尾场景标记悬空，本批第一个场景必须标记 bridgeFromPrevious=true。\n")
		} else {
			builder.WriteString("接续要求：本批是本章开头，无悬空承接；第一个场景不得标记 bridgeFromPrevious。\n")
		}
	} else if input.PreviousOpen {
		builder.WriteString("接续要求：本批紧接上一批的悬空段，第一个场景必须标记 bridgeFromPrevious=true。\n")
	} else {
		builder.WriteString("接续要求：上一批未悬空，本批第一个场景不得标记 bridgeFromPrevious。\n")
	}
	if input.BatchIndex == input.BatchTotal {
		builder.WriteString("本批是章节最后一批：若最后一个场景延续到下一章，标记 openToNext=true。\n")
	}
	builder.WriteString("\n正文开始：\n")
	builder.WriteString(input.Text)
	builder.WriteString("\n正文结束。")
	return builder.String()
}

func (p promptBuilder) repairUser(input batchPromptInput, previous string, problems []string) string {
	var builder strings.Builder
	builder.WriteString("你上一次的输出未通过服务端校验，请输出修正后的完整 JSON 对象（不要解释）。\n\n校验错误：\n")
	for _, problem := range problems {
		fmt.Fprintf(&builder, "- %s\n", problem)
	}
	builder.WriteString("\n上一次输出：\n")
	builder.WriteString(previous)
	builder.WriteString("\n\n")
	builder.WriteString(p.batchUser(input))
	return builder.String()
}

func (p promptBuilder) rerunUser(input batchPromptInput, previousResult, feedback string) string {
	var builder strings.Builder
	builder.WriteString(p.batchUser(input))
	if strings.TrimSpace(feedback) != "" {
		builder.WriteString("\n\n用户对上一版拆解的反馈：\n")
		builder.WriteString(strings.TrimSpace(feedback))
	}
	builder.WriteString("\n\n上一版完整拆解（供修正参考，不要照抄错误的边界）：\n")
	builder.WriteString(previousResult)
	builder.WriteString("\n\n请结合反馈输出本章的完整修正版 JSON。")
	return builder.String()
}
