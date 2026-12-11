package manuscript

import (
	"context"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"cliff/internal/httpx"
)

type cleaningRule struct {
	id            string
	description   string
	pattern       *regexp.Regexp
	maxLineLength int
}

type CleaningRuleView struct {
	ID          string `json:"id"`
	Description string `json:"description"`
}

type CleaningMatch struct {
	Line   int    `json:"line"`
	Offset int    `json:"offset"`
	Text   string `json:"text"`
	RuleID string `json:"ruleId"`
}

type CleaningPreview struct {
	Rules   []CleaningRuleView `json:"rules"`
	Matches []CleaningMatch    `json:"matches"`
}

var cleaningRules = []cleaningRule{
	{
		id:            "url",
		description:   "网址行",
		pattern:       regexp.MustCompile(`(?i).*(https?://|www\.)\S+.*`),
		maxLineLength: 120,
	},
	{
		id:            "ad",
		description:   "广告与推广行",
		pattern:       regexp.MustCompile(`.*(笔趣阁|天才一秒|一秒记住|请记住本|本站域名|手机用户请浏览|最快更新|无弹窗|最新章节|加入书签|投推荐票|求月票|求订阅|求收藏|求推荐|起点中文|晋江文学|纵横中文).*`),
		maxLineLength: 80,
	},
	{
		id:            "watermark",
		description:   "翻页水印行",
		pattern:       regexp.MustCompile(`.*(本章未完|点击下一页|继续阅读|下一页继续|加入书签方便阅读).*`),
		maxLineLength: 60,
	},
}

func cleaningRuleViews() []CleaningRuleView {
	views := make([]CleaningRuleView, 0, len(cleaningRules))
	for _, rule := range cleaningRules {
		views = append(views, CleaningRuleView{ID: rule.id, Description: rule.description})
	}
	return views
}

func findCleaningMatches(text string) []CleaningMatch {
	matches := make([]CleaningMatch, 0)
	offset := 0
	line := 0
	for _, content := range strings.Split(text, "\n") {
		line++
		trimmed := strings.TrimSpace(content)
		if trimmed != "" && utf8.RuneCountInString(trimmed) <= 120 {
			for _, rule := range cleaningRules {
				if utf8.RuneCountInString(trimmed) <= rule.maxLineLength && rule.pattern.MatchString(trimmed) {
					matches = append(matches, CleaningMatch{
						Line: line, Offset: offset, Text: trimmed, RuleID: rule.id,
					})
					break
				}
			}
		}
		offset += len(content) + 1
	}
	return matches
}

func (s *Service) CleaningPreview(ctx context.Context, bookID string) (CleaningPreview, error) {
	if _, err := s.requireSource(ctx, bookID); err != nil {
		return CleaningPreview{}, err
	}
	text, err := s.workingText(ctx, bookID)
	if err != nil {
		return CleaningPreview{}, err
	}
	return CleaningPreview{Rules: cleaningRuleViews(), Matches: findCleaningMatches(text)}, nil
}

func (s *Service) CleaningApply(ctx context.Context, actorID, bookID string, lines []int) (int, SourceView, error) {
	source, err := s.requireSource(ctx, bookID)
	if err != nil {
		return 0, SourceView{}, err
	}
	text, err := s.workingText(ctx, bookID)
	if err != nil {
		return 0, SourceView{}, err
	}
	matches := findCleaningMatches(text)
	valid := make(map[int]struct{}, len(matches))
	for _, match := range matches {
		valid[match.Line] = struct{}{}
	}
	selected := make(map[int]struct{})
	if len(lines) == 0 {
		for line := range valid {
			selected[line] = struct{}{}
		}
	} else {
		for _, line := range lines {
			if _, ok := valid[line]; !ok {
				return 0, SourceView{}, httpx.BadRequest("INVALID_LINE", "只能删除清洗预览中命中的行")
			}
			selected[line] = struct{}{}
		}
	}
	if len(selected) == 0 {
		return 0, toView(source, preview(text)), nil
	}

	allLines := strings.Split(text, "\n")
	kept := make([]string, 0, len(allLines))
	for index, content := range allLines {
		if _, removed := selected[index+1]; !removed {
			kept = append(kept, content)
		}
	}
	cleaned := strings.Join(kept, "\n")
	charCount := countCharacters(cleaned)
	sha := sha256Hex(cleaned)

	tx, err := s.repo.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, SourceView{}, err
	}
	defer tx.Rollback()
	at := nowStamp()
	if err := s.repo.deleteAllChaptersTx(ctx, tx, bookID); err != nil {
		return 0, SourceView{}, err
	}
	if err := s.repo.markCleanedTx(ctx, tx, bookID, charCount, sha, actorID, at); err != nil {
		return 0, SourceView{}, err
	}
	if err := s.texts.updateWorkingTx(ctx, tx, bookID, []byte(cleaned), at, actorID); err != nil {
		return 0, SourceView{}, err
	}
	if err := tx.Commit(); err != nil {
		return 0, SourceView{}, err
	}

	source.Cleaned = true
	source.SplitAt = nil
	source.CharCount = charCount
	source.ContentSHA = sha
	return len(selected), toView(source, preview(cleaned)), nil
}

func (s *Service) requireSource(ctx context.Context, bookID string) (sourceRow, error) {
	source, found, err := s.repo.findByBook(ctx, bookID)
	if err != nil {
		return sourceRow{}, err
	}
	if !found {
		return sourceRow{}, httpx.NotFound("NO_SOURCE", "这本书还没有导入原文")
	}
	return source, nil
}

func (s *Service) workingText(ctx context.Context, bookID string) (string, error) {
	data, err := s.texts.readWorking(ctx, bookID)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func nowStamp() string {
	return time.Now().UTC().Format(time.RFC3339)
}
