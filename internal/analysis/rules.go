package analysis

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxBatchRunes  = 12000
	maxAnchorRunes = 50
)

type ruleSegment struct {
	Start  int
	End    int
	Strong bool
}

type batchRange struct {
	Start int
	End   int
}

// splitRuleSegments 以空行为界切规则段；符号分隔行与小标题单独成段并标记强边界。
func splitRuleSegments(text string) []ruleSegment {
	segments := make([]ruleSegment, 0)
	start, offset := 0, 0
	hasContent := false
	for _, line := range strings.SplitAfter(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if hasContent {
				segments = append(segments, makeRuleSegment(text, start, offset))
				hasContent = false
			}
		} else if !hasContent {
			start = offset
			hasContent = true
		}
		offset += len(line)
	}
	if hasContent {
		segments = append(segments, makeRuleSegment(text, start, offset))
	}
	return segments
}

func makeRuleSegment(text string, start, end int) ruleSegment {
	trimmed := strings.TrimSpace(text[start:end])
	segment := ruleSegment{Start: start, End: end}
	if strings.Contains(trimmed, "\n") {
		return segment
	}
	if utf8.RuneCountInString(trimmed) <= 20 && isSymbolLine(trimmed) {
		segment.Strong = true
		return segment
	}
	if utf8.RuneCountInString(trimmed) <= 40 && !endsWithSentencePunctuation(trimmed) {
		segment.Strong = true
	}
	return segment
}

func isSymbolLine(line string) bool {
	hasSymbol := false
	for _, r := range line {
		switch {
		case unicode.IsSpace(r):
			continue
		case unicode.IsPunct(r) || unicode.IsSymbol(r):
			hasSymbol = true
		default:
			return false
		}
	}
	return hasSymbol
}

func endsWithSentencePunctuation(line string) bool {
	trimmed := strings.TrimRight(line, "”’」』）)】》〉\"'")
	if trimmed == "" {
		return false
	}
	last, _ := utf8.DecodeLastRuneInString(trimmed)
	return strings.ContainsRune("。！？!?；;…", last)
}

// batchRanges 把规则段装进 ≤12000 字的批次；超长单段按字符硬切。
func batchRanges(text string, segments []ruleSegment) []batchRange {
	batches := make([]batchRange, 0, 1)
	current := batchRange{Start: -1}
	flush := func() {
		if current.Start >= 0 {
			batches = append(batches, current)
			current = batchRange{Start: -1}
		}
	}
	for _, segment := range segments {
		if utf8.RuneCountInString(text[segment.Start:segment.End]) > maxBatchRunes {
			flush()
			batches = append(batches, splitLongSegment(text, segment)...)
			continue
		}
		length := utf8.RuneCountInString(text[segment.Start:segment.End])
		if current.Start < 0 {
			current = batchRange{Start: segment.Start, End: segment.End}
			continue
		}
		if utf8.RuneCountInString(text[current.Start:current.End])+length > maxBatchRunes {
			flush()
			current = batchRange{Start: segment.Start, End: segment.End}
			continue
		}
		current.End = segment.End
	}
	flush()
	if len(batches) == 0 && len(text) > 0 {
		batches = append(batches, batchRange{Start: 0, End: len(text)})
	}
	return batches
}

func splitLongSegment(text string, segment ruleSegment) []batchRange {
	chunks := make([]batchRange, 0, 2)
	runes := []rune(text[segment.Start:segment.End])
	byteOffsets := make([]int, 0, len(runes)+1)
	offset := segment.Start
	for _, r := range runes {
		byteOffsets = append(byteOffsets, offset)
		offset += utf8.RuneLen(r)
	}
	byteOffsets = append(byteOffsets, offset)
	for start := 0; start < len(runes); start += maxBatchRunes {
		end := start + maxBatchRunes
		if end > len(runes) {
			end = len(runes)
		}
		chunks = append(chunks, batchRange{Start: byteOffsets[start], End: byteOffsets[end]})
	}
	return chunks
}

func nextRuleBoundary(segments []ruleSegment, after int) (int, bool) {
	for _, segment := range segments {
		if segment.Start > after {
			return segment.Start, true
		}
	}
	return 0, false
}

// strongBoundaryInside 判断强边界是否被场景真正跨越：分隔行/小标题可以留在
// 场景尾部（其后仅有空白），但强边界之后还有正文时，同一场景不得包含它。
func strongBoundaryInside(text string, segments []ruleSegment, start, end int) bool {
	for _, segment := range segments {
		if segment.Strong && segment.Start > start && segment.End < end &&
			strings.TrimSpace(text[segment.End:end]) != "" {
			return true
		}
	}
	return false
}

func insideStrongSegment(segments []ruleSegment, offset int) bool {
	for _, segment := range segments {
		if segment.Strong && offset > segment.Start && offset < segment.End {
			return true
		}
	}
	return false
}
