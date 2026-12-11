package trinovel

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const maxPreviousOutputRunes = 1200

func systemPrompt() string {
	return "你是小说写作出题器。只输出一个 JSON 对象，不输出解释、代码块或多余文本。"
}

func ideaPrompt() string {
	return `生成一道中文「三词小说」题目，输出 JSON 对象：
{"protagonist":"主人公姓名","words":["词1","词2","词3"]}

要求：
1. protagonist：一个中文姓名，2–8 个字，避免俗套与常见组合；
2. words：恰好 3 个互不重复的中文词语，每个 1–12 个字，意象、物件、动作均可；
3. 只输出 JSON。`
}

func repairPrompt(previous string, problems []string) string {
	previous = truncateRunes(previous, maxPreviousOutputRunes)
	return ideaPrompt() + fmt.Sprintf("\n\n上一次输出：\n%s\n\n校验问题：%s\n请修正后重新输出 JSON。",
		previous, strings.Join(problems, "；"))
}

func truncateRunes(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	return string([]rune(value)[:limit]) + "…"
}
