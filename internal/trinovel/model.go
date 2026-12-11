package trinovel

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"cliff/internal/httpx"
)

const (
	PromptVersion = "trinovel-v1"

	minProtagonistRunes = 2
	maxProtagonistRunes = 8
	wordCount           = 3
	maxWordRunes        = 12
	maxContentRunes     = 2000
	maxFragmentRunes    = 2000
	maxIdeaTokens       = 200
	maxRepairs          = 1
)

type Idea struct {
	Protagonist string    `json:"protagonist"`
	Words       []string  `json:"words"`
	Fragment    *Fragment `json:"fragment"`
}

type Fragment struct {
	ID      string `json:"id"`
	Content string `json:"content"`
}

type Novel struct {
	ID          string    `json:"id"`
	Protagonist string    `json:"protagonist"`
	Words       []string  `json:"words"`
	Fragment    *Fragment `json:"fragment"`
	Content     string    `json:"content"`
	CreatedAt   string    `json:"createdAt"`
	UpdatedAt   string    `json:"updatedAt"`
}

type createInput struct {
	Protagonist string    `json:"protagonist"`
	Words       []string  `json:"words"`
	Fragment    *Fragment `json:"fragment"`
	Content     string    `json:"content"`
}

type updateInput struct {
	Content string `json:"content"`
}

type normalizedInput struct {
	Protagonist string
	Words       []string
	Fragment    *Fragment
	Content     string
}

func normalizeInput(in createInput) (normalizedInput, error) {
	protagonist, words, problems := normalizeIdea(in.Protagonist, in.Words)
	if len(problems) > 0 {
		return normalizedInput{}, httpx.BadRequest("INVALID_INPUT", problems[0])
	}
	content, err := normalizeContent(in.Content)
	if err != nil {
		return normalizedInput{}, err
	}
	fragment, err := normalizeFragment(in.Fragment)
	if err != nil {
		return normalizedInput{}, err
	}
	return normalizedInput{Protagonist: protagonist, Words: words, Fragment: fragment, Content: content}, nil
}

func normalizeIdea(protagonist string, words []string) (string, []string, []string) {
	problems := make([]string, 0, 2)
	protagonist = strings.TrimSpace(protagonist)
	if n := utf8.RuneCountInString(protagonist); n < minProtagonistRunes || n > maxProtagonistRunes {
		problems = append(problems, fmt.Sprintf("主人公名需为 %d–%d 个字", minProtagonistRunes, maxProtagonistRunes))
	}
	if len(words) != wordCount {
		problems = append(problems, fmt.Sprintf("词语必须恰好 %d 个", wordCount))
	}
	normalized := make([]string, 0, wordCount)
	seen := make(map[string]struct{}, len(words))
	for _, word := range words {
		word = strings.TrimSpace(word)
		if word == "" {
			problems = append(problems, "词语不能为空")
			continue
		}
		if n := utf8.RuneCountInString(word); n > maxWordRunes {
			problems = append(problems, fmt.Sprintf("词语「%s」不能超过 %d 字", word, maxWordRunes))
			continue
		}
		if _, ok := seen[word]; ok {
			problems = append(problems, fmt.Sprintf("词语「%s」重复", word))
			continue
		}
		seen[word] = struct{}{}
		normalized = append(normalized, word)
	}
	return protagonist, normalized, problems
}

func normalizeContent(content string) (string, error) {
	content = strings.TrimSpace(content)
	if content == "" || utf8.RuneCountInString(content) > maxContentRunes {
		return "", httpx.BadRequest("INVALID_INPUT", fmt.Sprintf("正文不能为空且不超过 %d 字", maxContentRunes))
	}
	return content, nil
}

func normalizeFragment(fragment *Fragment) (*Fragment, error) {
	if fragment == nil {
		return nil, nil
	}
	id := strings.TrimSpace(fragment.ID)
	content := strings.TrimSpace(fragment.Content)
	if id == "" && content == "" {
		return nil, nil
	}
	if id == "" || content == "" || utf8.RuneCountInString(content) > maxFragmentRunes {
		return nil, httpx.BadRequest("INVALID_INPUT", "灵感碎片参数不完整")
	}
	return &Fragment{ID: id, Content: content}, nil
}
