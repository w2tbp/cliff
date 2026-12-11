package manuscript

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"

	"cliff/internal/book"
	"cliff/internal/httpx"
	"cliff/internal/store"
	"cliff/internal/testdb"
)

type testEnv struct {
	svc    *Service
	books  *book.Service
	db     *store.DB
	owner  string
	bookID string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	db, err := store.Open(testdb.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec("INSERT INTO accounts(id, username, password_hash, created_at) VALUES('owner', 'owner', 'hash', '2026-12-03T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	books := book.New(db)
	created, err := books.Create(context.Background(), "owner", "测试书", "")
	if err != nil {
		t.Fatal(err)
	}
	return &testEnv{
		svc:    New(db, books),
		books:  books,
		db:     db,
		owner:  "owner",
		bookID: created.ID,
	}
}

func errorCode(t *testing.T, err error) string {
	t.Helper()
	var businessError *httpx.Error
	if !errors.As(err, &businessError) {
		t.Fatalf("期望业务错误，得到 %v", err)
	}
	return businessError.Code
}

func readWorking(t *testing.T, env *testEnv, bookID string) string {
	t.Helper()
	var data []byte
	if err := env.db.QueryRow("SELECT working FROM source_texts WHERE book_id = $1", bookID).Scan(&data); err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func readOriginal(env *testEnv, bookID string) ([]byte, error) {
	var data []byte
	err := env.db.QueryRow("SELECT original FROM source_texts WHERE book_id = $1", bookID).Scan(&data)
	return data, err
}

func TestAuditFieldsForManuscriptWrites(t *testing.T) {
	env := newTestEnv(t)
	if _, err := env.db.Exec(
		"INSERT INTO accounts(id, username, password_hash, created_at) VALUES('legacy', 'legacy', 'hash', '2026-12-03T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	text := "第一章 开端\n正常正文。\n天才一秒记住本站域名 www.example.com\n"
	if _, err := env.svc.Import(ctx, env.owner, env.bookID, "audit.txt", []byte(text), "", false); err != nil {
		t.Fatal(err)
	}

	var createdBy, updatedBy, createdAt, updatedAt string
	readSource := func() (string, string, string, string) {
		t.Helper()
		var values [4]string
		if err := env.db.QueryRow(`
			SELECT created_by, updated_by, created_at, updated_at FROM sources WHERE book_id = $1`, env.bookID).
			Scan(&values[0], &values[1], &values[2], &values[3]); err != nil {
			t.Fatal(err)
		}
		return values[0], values[1], values[2], values[3]
	}
	createdBy, updatedBy, createdAt, updatedAt = readSource()
	if createdBy != env.owner || updatedBy != env.owner || createdAt == "" || createdAt != updatedAt {
		t.Fatalf("sources 导入审计 = %s/%s/%s/%s", createdBy, updatedBy, createdAt, updatedAt)
	}

	var textCreatedBy, textUpdatedBy, textCreatedAt, textUpdatedAt string
	if err := env.db.QueryRow(`
		SELECT created_by, updated_by, created_at, updated_at FROM source_texts WHERE book_id = $1`, env.bookID).
		Scan(&textCreatedBy, &textUpdatedBy, &textCreatedAt, &textUpdatedAt); err != nil {
		t.Fatal(err)
	}
	if textCreatedBy != env.owner || textUpdatedBy != env.owner || textCreatedAt == "" || textCreatedAt != textUpdatedAt {
		t.Fatalf("source_texts 导入审计 = %s/%s/%s/%s",
			textCreatedBy, textUpdatedBy, textCreatedAt, textUpdatedAt)
	}

	if _, _, err := env.svc.Split(ctx, env.owner, env.bookID); err != nil {
		t.Fatal(err)
	}
	var chapterCreatedBy, chapterUpdatedBy, chapterCreatedAt, chapterUpdatedAt string
	if err := env.db.QueryRow(`
		SELECT created_by, updated_by, created_at, updated_at FROM chapters
		WHERE book_id = $1 ORDER BY position LIMIT 1`, env.bookID).
		Scan(&chapterCreatedBy, &chapterUpdatedBy, &chapterCreatedAt, &chapterUpdatedAt); err != nil {
		t.Fatal(err)
	}
	if chapterCreatedBy != env.owner || chapterUpdatedBy != env.owner ||
		chapterCreatedAt == "" || chapterCreatedAt != chapterUpdatedAt {
		t.Fatalf("chapters 切章审计 = %s/%s/%s/%s",
			chapterCreatedBy, chapterUpdatedBy, chapterCreatedAt, chapterUpdatedAt)
	}

	var chapterID string
	if err := env.db.QueryRow("SELECT id FROM chapters WHERE book_id = $1 ORDER BY position LIMIT 1",
		env.bookID).Scan(&chapterID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(
		"UPDATE chapters SET updated_at = '2000-01-01T00:00:00Z', updated_by = 'legacy' WHERE id = $1", chapterID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.RenameChapter(ctx, env.owner, env.bookID, chapterID, "新标题"); err != nil {
		t.Fatal(err)
	}
	if err := env.db.QueryRow(`
		SELECT created_by, updated_by, created_at, updated_at FROM chapters WHERE id = $1`, chapterID).
		Scan(&chapterCreatedBy, &chapterUpdatedBy, &chapterCreatedAt, &chapterUpdatedAt); err != nil {
		t.Fatal(err)
	}
	if chapterCreatedBy != env.owner || chapterUpdatedBy != env.owner ||
		chapterCreatedAt == "" || chapterUpdatedAt == "2000-01-01T00:00:00Z" {
		t.Fatalf("chapters 更新审计 = %s/%s/%s/%s",
			chapterCreatedBy, chapterUpdatedBy, chapterCreatedAt, chapterUpdatedAt)
	}

	if _, err := env.db.Exec(
		"UPDATE sources SET updated_at = '2000-01-01T00:00:00Z', updated_by = 'legacy' WHERE book_id = $1", env.bookID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(
		"UPDATE source_texts SET updated_at = '2000-01-01T00:00:00Z', updated_by = 'legacy' WHERE book_id = $1", env.bookID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := env.svc.CleaningApply(ctx, env.owner, env.bookID, nil); err != nil {
		t.Fatal(err)
	}
	createdBy, updatedBy, createdAt, updatedAt = readSource()
	if createdBy != env.owner || updatedBy != env.owner || createdAt == "" || updatedAt == "2000-01-01T00:00:00Z" {
		t.Fatalf("sources 清洗审计 = %s/%s/%s/%s", createdBy, updatedBy, createdAt, updatedAt)
	}
	if err := env.db.QueryRow(`
		SELECT created_by, updated_by, created_at, updated_at FROM source_texts WHERE book_id = $1`, env.bookID).
		Scan(&textCreatedBy, &textUpdatedBy, &textCreatedAt, &textUpdatedAt); err != nil {
		t.Fatal(err)
	}
	if textCreatedBy != env.owner || textUpdatedBy != env.owner ||
		textCreatedAt == "" || textUpdatedAt == "2000-01-01T00:00:00Z" {
		t.Fatalf("source_texts 清洗审计 = %s/%s/%s/%s",
			textCreatedBy, textUpdatedBy, textCreatedAt, textUpdatedAt)
	}
}

func TestImportUTF8Text(t *testing.T) {
	env := newTestEnv(t)
	input := "\uFEFF第一章 开端\r\n\r\n少年推开木门。\r\n"
	view, err := env.svc.Import(context.Background(), env.owner, env.bookID, "story.txt", []byte(input), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if view.Encoding != "UTF-8" || view.Cleaned || view.Split {
		t.Fatalf("view = %+v", view)
	}
	if want := countCharacters(normalizeText(input)); view.CharCount != want {
		t.Fatalf("charCount = %d, want %d", view.CharCount, want)
	}
	if view.Preview == "" || view.CreatedAt == "" {
		t.Fatalf("preview/createdAt 缺失: %+v", view)
	}
	working := readWorking(t, env, env.bookID)
	if strings.Contains(working, "\r") || strings.HasPrefix(working, "\uFEFF") {
		t.Fatalf("working.txt 未规范化: %q", working)
	}
	original, err := readOriginal(env, env.bookID)
	if err != nil || !bytes.Equal(original, []byte(input)) {
		t.Fatalf("数据库未保留原始字节, err = %v", err)
	}

	source, err := env.svc.Source(context.Background(), env.bookID)
	if err != nil || source.ID != view.ID || source.Preview == "" {
		t.Fatalf("source = %+v, err = %v", source, err)
	}
	after, err := env.books.Get(context.Background(), env.owner, env.bookID)
	if err != nil || after.Status != "imported" {
		t.Fatalf("book status = %+v, err = %v", after, err)
	}

	if _, err := env.svc.Import(context.Background(), env.owner, env.bookID, "story.txt", []byte(input), "", false); errorCode(t, err) != "IMPORT_EXISTS" {
		t.Fatalf("重复导入应 409，得到 %v", err)
	}
}

func TestImportGBKAndEncodingErrors(t *testing.T) {
	env := newTestEnv(t)
	text := "第一章 风起\n少年出发了，山高路远。"
	encoded, _, err := transform.Bytes(simplifiedchinese.GBK.NewEncoder(), []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	view, err := env.svc.Import(context.Background(), env.owner, env.bookID, "gbk.txt", encoded, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if view.Encoding != "GB18030" {
		t.Fatalf("自动识别 encoding = %s", view.Encoding)
	}
	if working := readWorking(t, env, env.bookID); working != text {
		t.Fatalf("working = %q", working)
	}

	env2 := newTestEnv(t)
	explicit, err := env2.svc.Import(context.Background(), env2.owner, env2.bookID, "gbk.txt", encoded, "gbk", false)
	if err != nil || explicit.Encoding != "GBK" {
		t.Fatalf("显式 GBK view = %+v, err = %v", explicit, err)
	}

	env3 := newTestEnv(t)
	if _, err := env3.svc.Import(context.Background(), env3.owner, env3.bookID, "gbk.txt", encoded, "UTF-8", false); errorCode(t, err) != "ENCODING_MISMATCH" {
		t.Fatalf("编码不符应 400，得到 %v", err)
	}
	if _, err := env3.svc.Import(context.Background(), env3.owner, env3.bookID, "a.txt", []byte("text"), "BIG5", false); errorCode(t, err) != "UNSUPPORTED_ENCODING" {
		t.Fatalf("不支持编码应 400，得到 %v", err)
	}
}

func TestImportValidation(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	if _, err := env.svc.Import(ctx, env.owner, env.bookID, "a.pdf", []byte("x"), "", false); errorCode(t, err) != "UNSUPPORTED_FILE" {
		t.Fatalf("扩展名应 400，得到 %v", err)
	}
	if _, err := env.svc.Import(ctx, env.owner, env.bookID, "a.txt", nil, "", false); errorCode(t, err) != "EMPTY_FILE" {
		t.Fatalf("空文件应 400，得到 %v", err)
	}
	if _, err := env.svc.Import(ctx, env.owner, env.bookID, "a.txt", []byte(" \n\r\n"), "", false); errorCode(t, err) != "EMPTY_FILE" {
		t.Fatalf("空白文本应 400，得到 %v", err)
	}
	large := bytes.Repeat([]byte("a"), maxFileBytes+1)
	if _, err := env.svc.Import(ctx, env.owner, env.bookID, "a.txt", large, "", false); errorCode(t, err) != "FILE_TOO_LARGE" {
		t.Fatalf("超限应 413，得到 %v", err)
	}
	if _, err := env.svc.Source(ctx, "missing-book"); errorCode(t, err) != "NO_SOURCE" {
		t.Fatalf("未导入应 404 NO_SOURCE，得到 %v", err)
	}
}

func TestReplaceImportClearsChapters(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	first, err := env.svc.Import(ctx, env.owner, env.bookID, "v1.txt", []byte("第一版正文内容。"), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`
		INSERT INTO chapters(id, book_id, position, title, start_offset, end_offset, char_count, content_sha, confidence, abnormal)
		VALUES('chapter-1', $1, 0, '第一章', 0, 5, 5, 'sha', 'high', '')`, env.bookID); err != nil {
		t.Fatal(err)
	}
	second, err := env.svc.Import(ctx, env.owner, env.bookID, "v2.txt", []byte("第二版正文内容。"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	if second.ID == first.ID {
		t.Fatal("替换导入应生成新来源 id")
	}
	var chapters int
	if err := env.db.QueryRow("SELECT COUNT(*) FROM chapters WHERE book_id = $1", env.bookID).Scan(&chapters); err != nil {
		t.Fatal(err)
	}
	if chapters != 0 {
		t.Fatalf("替换导入应清空章节，剩余 %d", chapters)
	}
	if working := readWorking(t, env, env.bookID); working != "第二版正文内容。" {
		t.Fatalf("working = %q", working)
	}
}

func TestPreviewLimitedTo500Runes(t *testing.T) {
	env := newTestEnv(t)
	text := strings.Repeat("文", 600)
	view, err := env.svc.Import(context.Background(), env.owner, env.bookID, "long.txt", []byte(text), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if utf8.RuneCountInString(view.Preview) != 500 {
		t.Fatalf("preview 长度 = %d", utf8.RuneCountInString(view.Preview))
	}
	if view.CharCount != 600 {
		t.Fatalf("charCount = %d", view.CharCount)
	}
}

func TestImportEpub(t *testing.T) {
	env := newTestEnv(t)
	data := buildEpub(t)
	view, err := env.svc.Import(context.Background(), env.owner, env.bookID, "book.epub", data, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if view.Encoding != "UTF-8" {
		t.Fatalf("epub encoding = %s", view.Encoding)
	}
	working := readWorking(t, env, env.bookID)
	for _, want := range []string{"The Beginning", "归途", "旅人沿着长河回到故乡"} {
		if !strings.Contains(working, want) {
			t.Fatalf("正文缺少 %q:\n%s", want, working)
		}
	}
	for _, unwanted := range []string{"目录链接", "bad()", "Chapter 1 "} {
		if strings.Contains(working, unwanted) {
			t.Fatalf("正文不应包含 %q:\n%s", unwanted, working)
		}
	}

	if _, err := env.svc.Import(context.Background(), env.owner, env.bookID, "broken.epub", []byte("not a zip"), "", false); errorCode(t, err) != "EPUB_INVALID" {
		t.Fatalf("损坏 EPUB 应 400，得到 %v", err)
	}
}

func buildEpub(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	add := func(name, content string) {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	add("mimetype", "application/epub+zip")
	add("META-INF/container.xml", `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`)
	add("OEBPS/content.opf", `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="book-id">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Test</dc:title></metadata>
  <manifest>
    <item id="c1" href="chapter%201.xhtml" media-type="application/xhtml+xml"/>
    <item id="c2" href="chapter2.xhtml" media-type="application/xhtml+xml"/>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
  </manifest>
  <spine>
    <itemref idref="c1"/>
    <itemref idref="c2"/>
    <itemref idref="nav"/>
  </spine>
</package>`)
	add("OEBPS/chapter 1.xhtml", `<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><body>
<h1>Chapter 1 The Beginning</h1>
<p>`+strings.Repeat("远方传来风笛，故事从此开始。", 5)+`</p>
<script>bad()</script>
</body></html>`)
	add("OEBPS/chapter2.xhtml", `<html><body><h1>第二章 归途</h1><p>`+
		strings.Repeat("旅人沿着长河回到故乡。", 6)+`</p></body></html>`)
	add("OEBPS/nav.xhtml", `<html><body><nav><a href="chapter 1.xhtml">目录链接</a></nav></body></html>`)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
