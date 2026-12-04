package inspiration

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"cliff/internal/httpx"
)

const (
	maxContentRunes = 2000
	maxTags         = 8
	maxTagRunes     = 16
)

type Inspiration struct {
	ID        string   `json:"id"`
	Content   string   `json:"content"`
	Tags      []string `json:"tags"`
	CreatedAt string   `json:"createdAt"`
	UpdatedAt string   `json:"updatedAt"`
}

func normalizeInput(content string, tags []string) (string, []string, error) {
	content = strings.TrimSpace(content)
	if content == "" || utf8.RuneCountInString(content) > maxContentRunes {
		return "", nil, httpx.BadRequest("INVALID_INPUT",
			fmt.Sprintf("正文不能为空且不超过 %d 字", maxContentRunes))
	}
	normalized := make([]string, 0, len(tags))
	seen := make(map[string]bool, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || seen[tag] {
			continue
		}
		if utf8.RuneCountInString(tag) > maxTagRunes {
			return "", nil, httpx.BadRequest("INVALID_INPUT",
				fmt.Sprintf("单个标签不能超过 %d 字", maxTagRunes))
		}
		seen[tag] = true
		normalized = append(normalized, tag)
	}
	if len(normalized) > maxTags {
		return "", nil, httpx.BadRequest("INVALID_INPUT",
			fmt.Sprintf("标签不能超过 %d 个", maxTags))
	}
	return content, normalized, nil
}
