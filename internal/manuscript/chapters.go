package manuscript

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"cliff/internal/httpx"
)

type Chapter struct {
	ID          string `json:"id"`
	BookID      string `json:"-"`
	Title       string `json:"title"`
	Position    int    `json:"position"`
	StartOffset int    `json:"startOffset"`
	EndOffset   int    `json:"endOffset"`
	CharCount   int    `json:"charCount"`
	ContentSHA  string `json:"contentSha"`
	Confidence  string `json:"confidence"`
	Abnormal    string `json:"abnormal"`
}

type ChapterContent struct {
	Chapter Chapter `json:"chapter"`
	Content string  `json:"content"`
}

const chapterSelect = `SELECT id, book_id, position, title, start_offset, end_offset,
	char_count, content_sha, confidence, abnormal FROM chapters`

func newID() string {
	return uuid.NewString()
}

func (r *repository) listChapters(ctx context.Context, bookID string) ([]Chapter, error) {
	rows, err := r.db.QueryContext(ctx, chapterSelect+" WHERE book_id = $1 ORDER BY position", bookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	chapters := make([]Chapter, 0)
	for rows.Next() {
		var chapter Chapter
		if err := rows.Scan(&chapter.ID, &chapter.BookID, &chapter.Position, &chapter.Title,
			&chapter.StartOffset, &chapter.EndOffset, &chapter.CharCount, &chapter.ContentSHA,
			&chapter.Confidence, &chapter.Abnormal); err != nil {
			return nil, err
		}
		chapters = append(chapters, chapter)
	}
	return chapters, rows.Err()
}

func (r *repository) findChapter(ctx context.Context, bookID, chapterID string) (Chapter, bool, error) {
	row := r.db.QueryRowContext(ctx, chapterSelect+" WHERE id = $1 AND book_id = $2", chapterID, bookID)
	var chapter Chapter
	err := row.Scan(&chapter.ID, &chapter.BookID, &chapter.Position, &chapter.Title,
		&chapter.StartOffset, &chapter.EndOffset, &chapter.CharCount, &chapter.ContentSHA,
		&chapter.Confidence, &chapter.Abnormal)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Chapter{}, false, nil
		}
		return Chapter{}, false, err
	}
	return chapter, true, nil
}

func (r *repository) insertChapterTx(ctx context.Context, tx *sql.Tx, chapter Chapter) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO chapters(id, book_id, position, title, start_offset, end_offset,
			char_count, content_sha, confidence, abnormal)
		VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		chapter.ID, chapter.BookID, chapter.Position, chapter.Title, chapter.StartOffset,
		chapter.EndOffset, chapter.CharCount, chapter.ContentSHA, chapter.Confidence, chapter.Abnormal)
	return err
}

func (r *repository) deleteAllChaptersTx(ctx context.Context, tx *sql.Tx, bookID string) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM chapters WHERE book_id = $1", bookID)
	return err
}

func (r *repository) deleteChapterTx(ctx context.Context, tx *sql.Tx, chapterID string) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM chapters WHERE id = $1", chapterID)
	return err
}

func (r *repository) updateChapterTitle(ctx context.Context, bookID, chapterID, title string) error {
	_, err := r.db.ExecContext(ctx,
		"UPDATE chapters SET title = $1, confidence = 'manual' WHERE id = $2 AND book_id = $3",
		title, chapterID, bookID)
	return err
}

func (r *repository) updateChapterEndTx(ctx context.Context, tx *sql.Tx, chapterID string, end, charCount int,
	contentSHA, abnormal string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE chapters SET end_offset = $1, char_count = $2, content_sha = $3,
			confidence = 'manual', abnormal = $4 WHERE id = $5`,
		end, charCount, contentSHA, abnormal, chapterID)
	return err
}

func (r *repository) shiftChapterOffsetsTx(ctx context.Context, tx *sql.Tx, bookID string, delta, fromOffset int) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE chapters SET start_offset = start_offset - $1, end_offset = end_offset - $2
		WHERE book_id = $3 AND start_offset >= $4`, delta, delta, bookID, fromOffset)
	return err
}

func (r *repository) negateChapterPositionsTx(ctx context.Context, tx *sql.Tx, bookID string) error {
	_, err := tx.ExecContext(ctx, "UPDATE chapters SET position = -position - 1 WHERE book_id = $1", bookID)
	return err
}

func (r *repository) setChapterPositionTx(ctx context.Context, tx *sql.Tx, bookID, chapterID string, position int) error {
	_, err := tx.ExecContext(ctx, "UPDATE chapters SET position = $1 WHERE id = $2 AND book_id = $3",
		position, chapterID, bookID)
	return err
}

func (r *repository) setChapterOffsetsTx(ctx context.Context, tx *sql.Tx, chapterID string, start, end int) error {
	_, err := tx.ExecContext(ctx, "UPDATE chapters SET start_offset = $1, end_offset = $2 WHERE id = $3",
		start, end, chapterID)
	return err
}

// renumberChaptersTx 先把位置全部改成互不冲突的负数，再按期望顺序写入，避开唯一约束。
func (r *repository) renumberChaptersTx(ctx context.Context, tx *sql.Tx, bookID string, orderedIDs []string) error {
	if err := r.negateChapterPositionsTx(ctx, tx, bookID); err != nil {
		return err
	}
	for position, id := range orderedIDs {
		if err := r.setChapterPositionTx(ctx, tx, bookID, id, position); err != nil {
			return err
		}
	}
	return nil
}

func (r *repository) markCleanedTx(ctx context.Context, tx *sql.Tx, bookID string, charCount int, contentSHA string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE sources SET cleaned = TRUE, split_at = NULL, char_count = $1, content_sha = $2
		WHERE book_id = $3`, charCount, contentSHA, bookID)
	return err
}

func (r *repository) markSplitTx(ctx context.Context, tx *sql.Tx, bookID, at string) error {
	_, err := tx.ExecContext(ctx, "UPDATE sources SET split_at = $1 WHERE book_id = $2", at, bookID)
	return err
}

func (r *repository) updateSourceStatsTx(ctx context.Context, tx *sql.Tx, bookID string, charCount int, contentSHA string) error {
	_, err := tx.ExecContext(ctx, "UPDATE sources SET char_count = $1, content_sha = $2 WHERE book_id = $3",
		charCount, contentSHA, bookID)
	return err
}

func (s *Service) ListChapters(ctx context.Context, bookID string) ([]Chapter, error) {
	return s.repo.listChapters(ctx, bookID)
}

func (s *Service) ChapterContent(ctx context.Context, bookID, chapterID string) (ChapterContent, error) {
	chapter, err := s.requireChapter(ctx, bookID, chapterID)
	if err != nil {
		return ChapterContent{}, err
	}
	text, err := s.workingText(bookID)
	if err != nil {
		return ChapterContent{}, err
	}
	if err := validateChapterRange(chapter, text); err != nil {
		return ChapterContent{}, err
	}
	return ChapterContent{Chapter: chapter, Content: text[chapter.StartOffset:chapter.EndOffset]}, nil
}

func (s *Service) RenameChapter(ctx context.Context, bookID, chapterID, title string) (Chapter, error) {
	chapter, err := s.requireChapter(ctx, bookID, chapterID)
	if err != nil {
		return Chapter{}, err
	}
	trimmed := strings.TrimSpace(title)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > 120 {
		return Chapter{}, httpx.BadRequest("INVALID_TITLE", "标题需为 1–120 个字符")
	}
	if err := s.repo.updateChapterTitle(ctx, bookID, chapter.ID, trimmed); err != nil {
		return Chapter{}, err
	}
	return s.requireChapter(ctx, bookID, chapterID)
}

func (s *Service) MergeChapters(ctx context.Context, bookID string, ids []string) ([]Chapter, error) {
	if len(ids) < 2 || hasDuplicates(ids) {
		return nil, httpx.BadRequest("INVALID_MERGE", "合并需要至少两个不重复的章节")
	}
	all, err := s.repo.listChapters(ctx, bookID)
	if err != nil {
		return nil, err
	}
	selected := make([]Chapter, 0, len(ids))
	for _, chapter := range all {
		if containsID(ids, chapter.ID) {
			selected = append(selected, chapter)
		}
	}
	if len(selected) != len(ids) {
		return nil, httpx.NotFound("CHAPTER_NOT_FOUND", "章节不存在")
	}
	for index := 1; index < len(selected); index++ {
		if selected[index].Position != selected[index-1].Position+1 {
			return nil, httpx.BadRequest("NOT_ADJACENT", "只能合并顺序相邻的章节")
		}
	}
	text, err := s.workingText(bookID)
	if err != nil {
		return nil, err
	}
	first := selected[0]
	last := selected[len(selected)-1]
	if err := validateChapterRange(first, text); err != nil {
		return nil, err
	}
	if err := validateChapterRange(last, text); err != nil {
		return nil, err
	}
	mergedContent := text[first.StartOffset:last.EndOffset]
	mergedCount := countCharacters(mergedContent)
	remaining := remainingOrder(all, selected[1:])

	tx, err := s.repo.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.repo.updateChapterEndTx(ctx, tx, first.ID, last.EndOffset, mergedCount,
		sha256Hex(mergedContent), abnormalFor(mergedCount)); err != nil {
		return nil, err
	}
	for _, chapter := range selected[1:] {
		if err := s.repo.deleteChapterTx(ctx, tx, chapter.ID); err != nil {
			return nil, err
		}
	}
	if err := s.repo.renumberChaptersTx(ctx, tx, bookID, remaining); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.repo.listChapters(ctx, bookID)
}

func (s *Service) SplitChapter(ctx context.Context, bookID, chapterID string, offset int) ([]Chapter, error) {
	chapter, err := s.requireChapter(ctx, bookID, chapterID)
	if err != nil {
		return nil, err
	}
	text, err := s.workingText(bookID)
	if err != nil {
		return nil, err
	}
	if err := validateChapterRange(chapter, text); err != nil {
		return nil, err
	}
	runes := []rune(text[chapter.StartOffset:chapter.EndOffset])
	if offset < 1 || offset >= len(runes) {
		return nil, httpx.BadRequest("INVALID_OFFSET", "拆分位置需在章节内容内部")
	}
	boundary := chapter.StartOffset + len(string(runes[:offset]))
	firstContent := text[chapter.StartOffset:boundary]
	secondContent := text[boundary:chapter.EndOffset]
	firstCount := countCharacters(firstContent)
	secondCount := countCharacters(secondContent)

	all, err := s.repo.listChapters(ctx, bookID)
	if err != nil {
		return nil, err
	}
	second := Chapter{
		ID:          newID(),
		BookID:      bookID,
		Title:       chapter.Title + "（续）",
		StartOffset: boundary,
		EndOffset:   chapter.EndOffset,
		CharCount:   secondCount,
		ContentSHA:  sha256Hex(secondContent),
		Confidence:  "manual",
		Abnormal:    abnormalFor(secondCount),
	}
	order := make([]string, 0, len(all)+1)
	for _, item := range all {
		order = append(order, item.ID)
		if item.ID == chapter.ID {
			order = append(order, second.ID)
		}
	}
	tempPosition := all[len(all)-1].Position + 1
	second.Position = tempPosition

	tx, err := s.repo.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.repo.updateChapterEndTx(ctx, tx, chapter.ID, boundary, firstCount,
		sha256Hex(firstContent), abnormalFor(firstCount)); err != nil {
		return nil, err
	}
	if err := s.repo.insertChapterTx(ctx, tx, second); err != nil {
		return nil, err
	}
	if err := s.repo.renumberChaptersTx(ctx, tx, bookID, order); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.repo.listChapters(ctx, bookID)
}

func (s *Service) DeleteChapter(ctx context.Context, bookID, chapterID string) ([]Chapter, error) {
	chapter, err := s.requireChapter(ctx, bookID, chapterID)
	if err != nil {
		return nil, err
	}
	text, err := s.workingText(bookID)
	if err != nil {
		return nil, err
	}
	if err := validateChapterRange(chapter, text); err != nil {
		return nil, err
	}
	updated := text[:chapter.StartOffset] + text[chapter.EndOffset:]
	removed := chapter.EndOffset - chapter.StartOffset
	remaining := make([]string, 0)
	all, err := s.repo.listChapters(ctx, bookID)
	if err != nil {
		return nil, err
	}
	for _, item := range all {
		if item.ID != chapter.ID {
			remaining = append(remaining, item.ID)
		}
	}

	tx, err := s.repo.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.texts.writeWorking(bookID, updated); err != nil {
		return nil, httpx.New(500, "TEXT_WRITE_FAILED", "原文文件写入失败")
	}
	if err := s.repo.deleteChapterTx(ctx, tx, chapter.ID); err != nil {
		return nil, err
	}
	if err := s.repo.shiftChapterOffsetsTx(ctx, tx, bookID, removed, chapter.EndOffset); err != nil {
		return nil, err
	}
	if err := s.repo.updateSourceStatsTx(ctx, tx, bookID, countCharacters(updated), sha256Hex(updated)); err != nil {
		return nil, err
	}
	if err := s.repo.renumberChaptersTx(ctx, tx, bookID, remaining); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.repo.listChapters(ctx, bookID)
}

func (s *Service) ReorderChapters(ctx context.Context, bookID string, ids []string) ([]Chapter, error) {
	all, err := s.repo.listChapters(ctx, bookID)
	if err != nil {
		return nil, err
	}
	if ids == nil || len(ids) != len(all) || hasDuplicates(ids) {
		return nil, httpx.BadRequest("INVALID_ORDER", "排序必须包含全部章节且不重复")
	}
	byID := make(map[string]Chapter, len(all))
	for _, chapter := range all {
		byID[chapter.ID] = chapter
	}
	ordered := make([]Chapter, 0, len(ids))
	for _, id := range ids {
		chapter, ok := byID[id]
		if !ok {
			return nil, httpx.BadRequest("INVALID_ORDER", "排序必须包含全部章节且不重复")
		}
		ordered = append(ordered, chapter)
	}
	text, err := s.workingText(bookID)
	if err != nil {
		return nil, err
	}
	byOffset := append([]Chapter(nil), ordered...)
	sort.Slice(byOffset, func(i, j int) bool { return byOffset[i].StartOffset < byOffset[j].StartOffset })
	cursor := 0
	for _, chapter := range byOffset {
		if chapter.StartOffset != cursor {
			return nil, textOutOfSync()
		}
		cursor = chapter.EndOffset
	}
	if cursor != len(text) {
		return nil, textOutOfSync()
	}

	var moved strings.Builder
	moved.Grow(len(text))
	offset := 0
	updated := make([]Chapter, 0, len(ordered))
	for _, chapter := range ordered {
		span := text[chapter.StartOffset:chapter.EndOffset]
		moved.WriteString(span)
		chapter.StartOffset = offset
		chapter.EndOffset = offset + len(span)
		offset += len(span)
		updated = append(updated, chapter)
	}

	tx, err := s.repo.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.repo.negateChapterPositionsTx(ctx, tx, bookID); err != nil {
		return nil, err
	}
	for position, chapter := range updated {
		if err := s.repo.setChapterPositionTx(ctx, tx, bookID, chapter.ID, position); err != nil {
			return nil, err
		}
		if err := s.repo.setChapterOffsetsTx(ctx, tx, chapter.ID, chapter.StartOffset, chapter.EndOffset); err != nil {
			return nil, err
		}
	}
	if err := s.repo.updateSourceStatsTx(ctx, tx, bookID, countCharacters(moved.String()),
		sha256Hex(moved.String())); err != nil {
		return nil, err
	}
	if err := s.texts.writeWorking(bookID, moved.String()); err != nil {
		return nil, httpx.New(500, "TEXT_WRITE_FAILED", "原文文件写入失败")
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.repo.listChapters(ctx, bookID)
}

func (s *Service) requireChapter(ctx context.Context, bookID, chapterID string) (Chapter, error) {
	chapter, found, err := s.repo.findChapter(ctx, bookID, chapterID)
	if err != nil {
		return Chapter{}, err
	}
	if !found {
		return Chapter{}, httpx.NotFound("CHAPTER_NOT_FOUND", "章节不存在")
	}
	return chapter, nil
}

func validateChapterRange(chapter Chapter, text string) error {
	if chapter.StartOffset < 0 || chapter.EndOffset > len(text) || chapter.StartOffset > chapter.EndOffset ||
		!validBoundary(text, chapter.StartOffset) || !validBoundary(text, chapter.EndOffset) {
		return textOutOfSync()
	}
	return nil
}

func validBoundary(text string, offset int) bool {
	return offset == len(text) || utf8.RuneStart(text[offset])
}

func textOutOfSync() error {
	return httpx.New(http.StatusInternalServerError, "TEXT_OUT_OF_SYNC", "章节边界与原文不一致，请重新切分")
}

func remainingOrder(all []Chapter, removed []Chapter) []string {
	dropped := make(map[string]struct{}, len(removed))
	for _, chapter := range removed {
		dropped[chapter.ID] = struct{}{}
	}
	ids := make([]string, 0, len(all)-len(removed))
	for _, chapter := range all {
		if _, ok := dropped[chapter.ID]; !ok {
			ids = append(ids, chapter.ID)
		}
	}
	return ids
}

func containsID(ids []string, id string) bool {
	for _, value := range ids {
		if value == id {
			return true
		}
	}
	return false
}

func hasDuplicates(ids []string) bool {
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			return true
		}
		seen[id] = struct{}{}
	}
	return false
}
