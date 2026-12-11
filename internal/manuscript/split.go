package manuscript

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	minChapterCharacters = 100
	maxChapterCharacters = 30000
	maxHeadingLength     = 40
	maxTitleLength       = 30
)

const numeralPattern = `[0-9零一二三四五六七八九十百千万两〇０-９]+`

var (
	numberedHeading = regexp.MustCompile(`^第\s*(` + numeralPattern + `)\s*([章回节卷集部篇])(.*)$`)
	namedHeading    = regexp.MustCompile(`^(序章|序言|楔子|引子|前言|尾声|终章|后记|番外篇?|卷首语)(.*)$`)
	englishHeading  = regexp.MustCompile(`(?i)^(chapter\s+[0-9]+)(.*)$`)
	separatorStart  = regexp.MustCompile(`^[：:、.\-—\s]`)
	separatorTrim   = regexp.MustCompile(`^[：:、.\-—\s]+`)
)

type heading struct {
	offset int
	end    int
	title  string
	number *int
	named  bool
}

type chapterDraft struct {
	title      string
	start      int
	end        int
	confidence string
}

func findHeadings(text string) []heading {
	headings := make([]heading, 0)
	offset := 0
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && utf8.RuneCountInString(trimmed) <= maxHeadingLength {
			if match, ok := matchHeading(trimmed, offset, offset+len(line)); ok {
				headings = append(headings, match)
			}
		}
		offset += len(line) + 1
	}
	return headings
}

func matchHeading(line string, offset, end int) (heading, bool) {
	if groups := numberedHeading.FindStringSubmatch(line); groups != nil {
		rawSuffix := groups[3]
		if suffix, separated := cleanSuffix(rawSuffix); separated {
			label := "第" + groups[1] + groups[2]
			title := label
			if suffix != "" {
				title = label + " " + suffix
			}
			return heading{offset: offset, end: end, title: strings.TrimSpace(title),
				number: parseNumeral(groups[1])}, true
		}
	}
	if groups := namedHeading.FindStringSubmatch(line); groups != nil {
		rawSuffix := groups[2]
		if suffix, separated := cleanSuffix(rawSuffix); separated {
			title := groups[1]
			if suffix != "" {
				title = groups[1] + " " + suffix
			}
			return heading{offset: offset, end: end, title: strings.TrimSpace(title), named: true}, true
		}
	}
	if groups := englishHeading.FindStringSubmatch(line); groups != nil {
		suffix := strings.TrimSpace(groups[2])
		if utf8.RuneCountInString(suffix) <= maxTitleLength {
			title := strings.TrimSpace(groups[1] + " " + suffix)
			digits := strings.Map(func(r rune) rune {
				if r >= '0' && r <= '9' {
					return r
				}
				return -1
			}, groups[1])
			return heading{offset: offset, end: end, title: title, number: parseNumeral(digits)}, true
		}
	}
	return heading{}, false
}

func cleanSuffix(raw string) (string, bool) {
	if raw != "" && !separatorStart.MatchString(raw) {
		return "", false
	}
	suffix := strings.TrimSpace(separatorTrim.ReplaceAllString(strings.TrimSpace(raw), ""))
	if utf8.RuneCountInString(suffix) > maxTitleLength {
		return "", false
	}
	return suffix, true
}

func parseNumeral(raw string) *int {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil
	}
	var ascii strings.Builder
	for _, r := range value {
		if r >= '０' && r <= '９' {
			ascii.WriteRune('0' + r - '０')
		} else {
			ascii.WriteRune(r)
		}
	}
	value = ascii.String()
	if strings.Trim(value, "0123456789") == "" {
		number, err := strconv.Atoi(value)
		if err != nil {
			return nil
		}
		return &number
	}
	digits := map[rune]int{
		'零': 0, '〇': 0, '一': 1, '二': 2, '两': 2, '三': 3, '四': 4,
		'五': 5, '六': 6, '七': 7, '八': 8, '九': 9,
	}
	units := map[rune]int{'十': 10, '百': 100, '千': 1000, '万': 10000}
	total := 0
	current := 0
	for _, r := range value {
		if digit, ok := digits[r]; ok {
			current = digit
			continue
		}
		unit, ok := units[r]
		if !ok {
			return nil
		}
		if unit == 10000 {
			total = (total + max(current, 1)) * unit
		} else {
			total += max(current, 1) * unit
		}
		current = 0
	}
	number := total + current
	return &number
}

func headingConfidence(headings []heading) string {
	numbered := 0
	for _, item := range headings {
		if item.number != nil {
			numbered++
		}
	}
	if numbered >= 3 && numbered >= len(headings)/2 {
		return "high"
	}
	return "medium"
}

func sequentialHeading(headings []heading, index int) bool {
	current := headings[index]
	if current.number == nil {
		return false
	}
	for previous := index - 1; previous >= 0; previous-- {
		if headings[previous].number != nil {
			return *current.number == *headings[previous].number+1
		}
	}
	return *current.number == 1 || *current.number == 0
}

func abnormalFor(count int) string {
	switch {
	case count < minChapterCharacters:
		return "TOO_SHORT"
	case count > maxChapterCharacters:
		return "TOO_LONG"
	default:
		return ""
	}
}

func buildDrafts(text string) []chapterDraft {
	headings := findHeadings(text)
	if len(headings) == 0 {
		return []chapterDraft{{title: "全文", start: 0, end: len(text), confidence: "low"}}
	}
	drafts := make([]chapterDraft, 0, len(headings)+1)
	first := headings[0].offset
	if strings.TrimSpace(text[:first]) != "" {
		drafts = append(drafts, chapterDraft{title: "开篇", start: 0, end: first, confidence: "low"})
	}
	overall := headingConfidence(headings)
	for index, item := range headings {
		end := len(text)
		if index+1 < len(headings) {
			end = headings[index+1].offset
		}
		confidence := "medium"
		if !item.named && overall == "high" && sequentialHeading(headings, index) {
			confidence = "high"
		}
		drafts = append(drafts, chapterDraft{title: item.title, start: item.offset, end: end, confidence: confidence})
	}
	return drafts
}

func (s *Service) Split(ctx context.Context, actorID, bookID string) (int, []Chapter, error) {
	if _, err := s.requireSource(ctx, bookID); err != nil {
		return 0, nil, err
	}
	text, err := s.workingText(ctx, bookID)
	if err != nil {
		return 0, nil, err
	}
	drafts := buildDrafts(text)
	chapters := make([]Chapter, 0, len(drafts))
	for position, draft := range drafts {
		content := text[draft.start:draft.end]
		count := countCharacters(content)
		chapters = append(chapters, Chapter{
			ID:          newID(),
			BookID:      bookID,
			Title:       draft.title,
			Position:    position,
			StartOffset: draft.start,
			EndOffset:   draft.end,
			CharCount:   count,
			ContentSHA:  sha256Hex(content),
			Confidence:  draft.confidence,
			Abnormal:    abnormalFor(count),
		})
	}

	tx, err := s.repo.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback()
	at := nowStamp()
	if err := s.repo.deleteAllChaptersTx(ctx, tx, bookID); err != nil {
		return 0, nil, err
	}
	for _, chapter := range chapters {
		if err := s.repo.insertChapterTx(ctx, tx, chapter, actorID, at); err != nil {
			return 0, nil, err
		}
	}
	if err := s.repo.markSplitTx(ctx, tx, bookID, at, actorID); err != nil {
		return 0, nil, err
	}
	if err := tx.Commit(); err != nil {
		return 0, nil, err
	}
	list, err := s.repo.listChapters(ctx, bookID)
	if err != nil {
		return 0, nil, err
	}
	return len(chapters), list, nil
}
