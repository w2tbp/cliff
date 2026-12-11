package manuscript

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestParseNumeral(t *testing.T) {
	cases := map[string]int{
		"一": 1, "十": 10, "十二": 12, "二十": 20, "一百零三": 103, "两千": 2000,
		"一万二千": 12000, "１２": 12, "0": 0,
	}
	for raw, want := range cases {
		got := parseNumeral(raw)
		if got == nil || *got != want {
			t.Fatalf("parseNumeral(%q) = %v, want %d", raw, got, want)
		}
	}
	for _, raw := range []string{"", "甲", "第"} {
		if got := parseNumeral(raw); got != nil {
			t.Fatalf("parseNumeral(%q) = %d, want nil", raw, *got)
		}
	}
}

func TestSplitRules(t *testing.T) {
	text := "引子文字\n序章：风起\n正文\n第一章 出发\n正文\n第二章：远行\n正文\nChapter 3 归来\n正文\n尾声\n"
	headings := findHeadings(text)
	if len(headings) != 5 {
		t.Fatalf("headings = %d, want 5", len(headings))
	}
	wantTitles := []string{"序章 风起", "第一章 出发", "第二章 远行", "Chapter 3 归来", "尾声"}
	for index, want := range wantTitles {
		if headings[index].title != want {
			t.Fatalf("heading[%d] = %q, want %q", index, headings[index].title, want)
		}
	}
	if headings[0].number != nil || !headings[0].named {
		t.Fatalf("序章 应无数值且标记 named")
	}
	if headings[1].number == nil || *headings[1].number != 1 || headings[1].named {
		t.Fatalf("第一章 数值解析错误")
	}
	if headings[3].number == nil || *headings[3].number != 3 {
		t.Fatalf("Chapter 3 数值解析错误")
	}

	drafts := buildDrafts(text)
	if len(drafts) != 6 {
		t.Fatalf("drafts = %d, want 6（含开篇）", len(drafts))
	}
	if drafts[0].title != "开篇" || drafts[0].confidence != "low" {
		t.Fatalf("开篇 draft = %+v", drafts[0])
	}
	last := drafts[len(drafts)-1]
	if last.end != len(text) {
		t.Fatalf("末章 end = %d, want %d", last.end, len(text))
	}
}

func TestSplitRulesFallbackAndAbnormal(t *testing.T) {
	drafts := buildDrafts("没有章节标题的一段正文。")
	if len(drafts) != 1 || drafts[0].title != "全文" || drafts[0].confidence != "low" {
		t.Fatalf("无标题 drafts = %+v", drafts)
	}
	if abnormalFor(99) != "TOO_SHORT" || abnormalFor(100) != "" || abnormalFor(30001) != "TOO_LONG" {
		t.Fatal("abnormal 阈值错误")
	}
}

func TestCleaningPreviewAndApply(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	text := "第一章 开端\n正常正文。\n天才一秒记住本站域名 www.example.com\n请收藏本站。\n本章未完，点击下一页继续阅读\n"
	if _, err := env.svc.Import(ctx, env.owner, env.bookID, "novel.txt", []byte(text), "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`
		INSERT INTO chapters(id, book_id, position, title, start_offset, end_offset, char_count, content_sha, confidence, abnormal)
		VALUES('old-chapter', $1, 0, '旧章', 0, 10, 10, 'sha', 'high', '')`, env.bookID); err != nil {
		t.Fatal(err)
	}

	preview, err := env.svc.CleaningPreview(ctx, env.bookID)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Rules) != 3 || len(preview.Matches) != 2 {
		t.Fatalf("preview = %+v", preview)
	}
	if preview.Matches[0].Line != 3 || preview.Matches[0].RuleID != "url" {
		t.Fatalf("match[0] = %+v", preview.Matches[0])
	}
	if _, _, err := env.svc.CleaningApply(ctx, env.owner, env.bookID, []int{2}); errorCode(t, err) != "INVALID_LINE" {
		t.Fatalf("未命中行应 400，得到 %v", err)
	}

	removed, view, err := env.svc.CleaningApply(ctx, env.owner, env.bookID, []int{3})
	if err != nil || removed != 1 {
		t.Fatalf("apply removed = %d, err = %v", removed, err)
	}
	if !view.Cleaned || view.Split {
		t.Fatalf("apply 后 source = %+v", view)
	}
	wantText := "第一章 开端\n正常正文。\n请收藏本站。\n本章未完，点击下一页继续阅读\n"
	if working := readWorking(t, env, env.bookID); working != wantText {
		t.Fatalf("working = %q, want %q", working, wantText)
	}
	if view.CharCount != countCharacters(wantText) {
		t.Fatalf("charCount = %d", view.CharCount)
	}
	var chapters int
	if err := env.db.QueryRow("SELECT COUNT(*) FROM chapters WHERE book_id = $1", env.bookID).Scan(&chapters); err != nil || chapters != 0 {
		t.Fatalf("apply 后 chapters = %d, err = %v", chapters, err)
	}

	second, err := env.svc.CleaningPreview(ctx, env.bookID)
	if err != nil || len(second.Matches) != 1 {
		t.Fatalf("二次预览 matches = %d, err = %v", len(second.Matches), err)
	}
	removed, _, err = env.svc.CleaningApply(ctx, env.owner, env.bookID, nil)
	if err != nil || removed != 1 {
		t.Fatalf("全量 apply removed = %d, err = %v", removed, err)
	}
	if working := readWorking(t, env, env.bookID); working != "第一章 开端\n正常正文。\n请收藏本站。\n" {
		t.Fatalf("全量清洗 working = %q", working)
	}
}

func TestSplitAndChapterOperations(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	text := "序章：风起\n" + strings.Repeat("序章正文。", 20) + "\n" +
		"第一章 出发\n" + strings.Repeat("第一章正文。", 20) + "\n" +
		"第二章 远行\n" + strings.Repeat("第二章正文。", 20) + "\n" +
		"第三章 归来\n" + strings.Repeat("第三章正文。", 20) + "\n"
	if _, err := env.svc.Import(ctx, env.owner, env.bookID, "novel.txt", []byte(text), "", false); err != nil {
		t.Fatal(err)
	}
	count, chapters, err := env.svc.Split(ctx, env.owner, env.bookID)
	if err != nil || count != 4 || len(chapters) != 4 {
		t.Fatalf("split count = %d, chapters = %d, err = %v", count, len(chapters), err)
	}
	wantTitles := []string{"序章 风起", "第一章 出发", "第二章 远行", "第三章 归来"}
	wantConfidence := []string{"medium", "high", "high", "high"}
	for index, chapter := range chapters {
		if chapter.Title != wantTitles[index] || chapter.Confidence != wantConfidence[index] {
			t.Fatalf("chapter[%d] = %+v", index, chapter)
		}
		if chapter.Position != index || chapter.ContentSHA == "" {
			t.Fatalf("chapter[%d] 位置或 sha 异常: %+v", index, chapter)
		}
		if index > 0 && chapters[index-1].EndOffset != chapter.StartOffset {
			t.Fatalf("章节偏移不连续: %d", index)
		}
	}
	if chapters[len(chapters)-1].EndOffset != len(text) {
		t.Fatalf("末章未覆盖全文")
	}

	content, err := env.svc.ChapterContent(ctx, env.bookID, chapters[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if content.Content != text[chapters[0].StartOffset:chapters[0].EndOffset] ||
		content.Chapter.ID != chapters[0].ID {
		t.Fatalf("章节正文截取错误")
	}
	if _, err := env.svc.ChapterContent(ctx, env.bookID, "missing"); errorCode(t, err) != "CHAPTER_NOT_FOUND" {
		t.Fatalf("缺少章节应 404，得到 %v", err)
	}

	if _, err := env.svc.RenameChapter(ctx, env.owner, env.bookID, chapters[0].ID, "  "); errorCode(t, err) != "INVALID_TITLE" {
		t.Fatalf("空标题应 400，得到 %v", err)
	}
	renamed, err := env.svc.RenameChapter(ctx, env.owner, env.bookID, chapters[0].ID, "  新序章  ")
	if err != nil || renamed.Title != "新序章" || renamed.Confidence != "manual" {
		t.Fatalf("rename = %+v, err = %v", renamed, err)
	}

	if _, err := env.svc.MergeChapters(ctx, env.owner, env.bookID, []string{chapters[0].ID, chapters[2].ID}); errorCode(t, err) != "NOT_ADJACENT" {
		t.Fatalf("不相邻合并应 400，得到 %v", err)
	}
	if _, err := env.svc.MergeChapters(ctx, env.owner, env.bookID, []string{chapters[0].ID, chapters[0].ID}); errorCode(t, err) != "INVALID_MERGE" {
		t.Fatalf("重复合并应 400，得到 %v", err)
	}
	merged, err := env.svc.MergeChapters(ctx, env.owner, env.bookID, []string{chapters[1].ID, chapters[2].ID})
	if err != nil || len(merged) != 3 {
		t.Fatalf("merge = %d 章, err = %v", len(merged), err)
	}
	if merged[1].Title != "第一章 出发" || merged[1].Confidence != "manual" ||
		merged[1].EndOffset != chapters[2].EndOffset {
		t.Fatalf("merged chapter = %+v", merged[1])
	}
	if merged[1].ContentSHA != sha256Hex(text[merged[1].StartOffset:merged[1].EndOffset]) {
		t.Fatalf("合并后 sha 未更新")
	}

	if _, err := env.svc.SplitChapter(ctx, env.owner, env.bookID, merged[1].ID, 0); errorCode(t, err) != "INVALID_OFFSET" {
		t.Fatalf("非法拆分位置应 400，得到 %v", err)
	}
	runeCount := utf8.RuneCountInString(text[merged[1].StartOffset:merged[1].EndOffset])
	if _, err := env.svc.SplitChapter(ctx, env.owner, env.bookID, merged[1].ID, runeCount); errorCode(t, err) != "INVALID_OFFSET" {
		t.Fatalf("章节末尾拆分应 400，得到 %v", err)
	}
	split, err := env.svc.SplitChapter(ctx, env.owner, env.bookID, merged[1].ID, 5)
	if err != nil || len(split) != 4 {
		t.Fatalf("splitChapter = %d 章, err = %v", len(split), err)
	}
	if split[2].Title != "第一章 出发（续）" || split[2].Confidence != "manual" {
		t.Fatalf("拆分章 = %+v", split[2])
	}
	if text[split[1].StartOffset:split[1].EndOffset]+text[split[2].StartOffset:split[2].EndOffset] !=
		text[merged[1].StartOffset:merged[1].EndOffset] {
		t.Fatalf("拆分后正文不连续")
	}

	before := make(map[string]string, len(split))
	for _, chapter := range split {
		before[chapter.ID] = text[chapter.StartOffset:chapter.EndOffset]
	}
	ids := []string{split[3].ID, split[0].ID, split[1].ID, split[2].ID}
	reordered, err := env.svc.ReorderChapters(ctx, env.owner, env.bookID, ids)
	if err != nil || len(reordered) != 4 {
		t.Fatalf("reorder err = %v", err)
	}
	for index, chapter := range reordered {
		if chapter.ID != ids[index] || chapter.Position != index {
			t.Fatalf("reorder[%d] = %+v", index, chapter)
		}
		content, err := env.svc.ChapterContent(ctx, env.bookID, chapter.ID)
		if err != nil || content.Content != before[chapter.ID] {
			t.Fatalf("调序后章节正文改变: %s, err = %v", chapter.ID, err)
		}
	}
	if _, err := env.svc.ReorderChapters(ctx, env.owner, env.bookID, ids[:3]); errorCode(t, err) != "INVALID_ORDER" {
		t.Fatalf("缺章排序应 400，得到 %v", err)
	}

	deletedChapter := reordered[0]
	workingBefore := readWorking(t, env, env.bookID)
	afterDelete, err := env.svc.DeleteChapter(ctx, env.owner, env.bookID, deletedChapter.ID)
	if err != nil || len(afterDelete) != 3 {
		t.Fatalf("delete err = %v", err)
	}
	wantWorking := workingBefore[:deletedChapter.StartOffset] + workingBefore[deletedChapter.EndOffset:]
	if working := readWorking(t, env, env.bookID); working != wantWorking {
		t.Fatalf("删除章节未删除正文")
	}
	if afterDelete[0].StartOffset != 0 {
		t.Fatalf("删除后首章 start = %d", afterDelete[0].StartOffset)
	}
	source, err := env.svc.Source(ctx, env.bookID)
	if err != nil || source.CharCount != countCharacters(wantWorking) {
		t.Fatalf("删除后 source = %+v, err = %v", source, err)
	}
}

func TestChapterOperationsWithoutSource(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	if _, err := env.svc.CleaningPreview(ctx, env.bookID); errorCode(t, err) != "NO_SOURCE" {
		t.Fatalf("无来源预览应 404，得到 %v", err)
	}
	if _, _, err := env.svc.Split(ctx, env.owner, env.bookID); errorCode(t, err) != "NO_SOURCE" {
		t.Fatalf("无来源切章应 404，得到 %v", err)
	}
	if chapters, err := env.svc.ListChapters(ctx, env.bookID); err != nil || len(chapters) != 0 {
		t.Fatalf("无章节列表 = %d, err = %v", len(chapters), err)
	}
}
