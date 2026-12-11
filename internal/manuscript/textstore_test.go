package manuscript

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

var (
	errUnexpectedText = errors.New("读到了未写入的文本")
	errInvalidUTF8    = errors.New("预览不是合法 UTF-8")
)

func TestLargeWorkingTextAndByteOffsets(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	text := "第一章 开端\n" + strings.Repeat("山川湖海，日月星辰。\n", 60000)
	if len(text) < 1<<20 {
		t.Fatalf("测试文本过小: %d", len(text))
	}
	if _, err := env.svc.Import(ctx, env.owner, env.bookID, "large.txt", []byte(text), "", false); err != nil {
		t.Fatal(err)
	}
	if working := readWorking(t, env, env.bookID); working != text {
		t.Fatalf("工作文本长度 = %d, want %d", len(working), len(text))
	}
	boundary := len(text) / 2
	for !utf8.RuneStart(text[boundary]) {
		boundary--
	}
	for position, span := range []struct{ start, end int }{{0, boundary}, {boundary, len(text)}} {
		if _, err := env.db.Exec(`
			INSERT INTO chapters(id, book_id, position, title, start_offset, end_offset, char_count, content_sha, confidence, abnormal)
			VALUES($1, $2, $3, $4, $5, $6, $7, 'sha', 'manual', '')`,
			string(rune('a'+position)), env.bookID, position, "章", span.start, span.end,
			countCharacters(text[span.start:span.end])); err != nil {
			t.Fatal(err)
		}
	}
	chapters, err := env.svc.ListChapters(ctx, env.bookID)
	if err != nil {
		t.Fatal(err)
	}
	if len(chapters) != 2 {
		t.Fatalf("chapters = %d", len(chapters))
	}
	for _, want := range []struct {
		id      string
		content string
	}{
		{"a", text[:boundary]},
		{"b", text[boundary:]},
	} {
		content, err := env.svc.ChapterContent(ctx, env.bookID, want.id)
		if err != nil {
			t.Fatal(err)
		}
		if content.Content != want.content {
			t.Fatalf("章节 %s 字节切片错误: got %d bytes, want %d", want.id, len(content.Content), len(want.content))
		}
	}
	preview, err := env.svc.Source(ctx, env.bookID)
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.ValidString(preview.Preview) || len([]rune(preview.Preview)) != 500 {
		t.Fatalf("preview 非法: %d runes", utf8.RuneCountInString(preview.Preview))
	}
}

func TestTextStoreRangeRejectsPartialUTF8(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	text := "第一章\n甲乙丙丁"
	if _, err := env.svc.Import(ctx, env.owner, env.bookID, "a.txt", []byte(text), "", false); err != nil {
		t.Fatal(err)
	}
	texts := newTextStore(env.db)
	data, size, err := texts.readWorkingRange(ctx, env.bookID, 0, len(text))
	if err != nil || string(data) != text || size != len(text) {
		t.Fatalf("完整读取失败: data=%q size=%d err=%v", data, size, err)
	}
	if _, _, err := texts.readWorkingRange(ctx, env.bookID, 4, 6); errorCode(t, err) != "TEXT_OUT_OF_SYNC" {
		t.Fatalf("非字符边界应报错，得到 %v", err)
	}
	if _, _, err := texts.readWorkingRange(ctx, env.bookID, -1, 3); errorCode(t, err) != "TEXT_OUT_OF_SYNC" {
		t.Fatalf("负偏移应报错，得到 %v", err)
	}
	if _, _, err := texts.readWorkingRange(ctx, env.bookID, 0, len(text)+1); errorCode(t, err) != "TEXT_OUT_OF_SYNC" {
		t.Fatalf("越界应报错，得到 %v", err)
	}
}

func TestChapterContentDetectsStaleOffsets(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	text := "第一章\n正文内容"
	if _, err := env.svc.Import(ctx, env.owner, env.bookID, "a.txt", []byte(text), "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`
		INSERT INTO chapters(id, book_id, position, title, start_offset, end_offset, char_count, content_sha, confidence, abnormal)
		VALUES('stale', $1, 0, '第一章', 0, 999, 2, 'sha', 'high', '')`, env.bookID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.ChapterContent(ctx, env.bookID, "stale"); errorCode(t, err) != "TEXT_OUT_OF_SYNC" {
		t.Fatalf("过期边界应报 TEXT_OUT_OF_SYNC，得到 %v", err)
	}
}

func TestConcurrentWorkingTextReadWrite(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	texts := newTextStore(env.db)
	values := [][]byte{
		[]byte(strings.Repeat("甲", 40000)),
		[]byte(strings.Repeat("乙", 40000)),
	}
	tx, err := env.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := texts.upsertTx(ctx, tx, env.bookID, values[0], values[0], nowStamp(), env.owner); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 8)
	for reader := 0; reader < 4; reader++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for round := 0; round < 50; round++ {
				data, err := texts.readWorking(ctx, env.bookID)
				if err != nil {
					errCh <- err
					return
				}
				if !bytes.Equal(data, values[0]) && !bytes.Equal(data, values[1]) {
					errCh <- errUnexpectedText
					return
				}
				prefix, err := texts.readWorkingPrefix(ctx, env.bookID, previewBytes)
				if err != nil {
					errCh <- err
					return
				}
				if !utf8.Valid(prefix) {
					errCh <- errInvalidUTF8
					return
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for round := 0; round < 50; round++ {
			tx, err := env.db.BeginTx(ctx, nil)
			if err != nil {
				errCh <- err
				return
			}
			if err := texts.updateWorkingTx(ctx, tx, env.bookID, values[round%2], nowStamp(), env.owner); err != nil {
				tx.Rollback()
				errCh <- err
				return
			}
			if err := tx.Commit(); err != nil {
				errCh <- err
				return
			}
		}
	}()
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
}
