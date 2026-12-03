// Package manuscript 实现原文导入、私有存储与来源元数据（清洗与切章由后续任务补全）。
package manuscript

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"cliff/internal/book"
	"cliff/internal/httpx"
	"cliff/internal/store"
)

const maxFileBytes = 20 << 20

type SourceView struct {
	ID        string `json:"id"`
	BookID    string `json:"bookId"`
	Filename  string `json:"filename"`
	Encoding  string `json:"encoding"`
	ByteSize  int64  `json:"byteSize"`
	CharCount int    `json:"charCount"`
	Cleaned   bool   `json:"cleaned"`
	Split     bool   `json:"split"`
	CreatedAt string `json:"createdAt"`
	Preview   string `json:"preview"`
}

type Service struct {
	books *book.Service
	repo  *repository
	texts textStore
}

func New(db *store.DB, books *book.Service, textsRoot string) *Service {
	return &Service{
		books: books,
		repo:  &repository{db: db},
		texts: textStore{root: textsRoot},
	}
}

func (s *Service) Import(ctx context.Context, bookID, filename string, data []byte, encoding string, replace bool) (SourceView, error) {
	name := strings.ToLower(filename)
	epub := strings.HasSuffix(name, ".epub")
	if !epub && !strings.HasSuffix(name, ".txt") && !strings.HasSuffix(name, ".md") {
		return SourceView{}, httpx.BadRequest("UNSUPPORTED_FILE", "仅支持 .txt、.md 或 .epub 文件")
	}
	if len(data) == 0 {
		return SourceView{}, httpx.BadRequest("EMPTY_FILE", "文件内容为空")
	}
	if len(data) > maxFileBytes {
		return SourceView{}, httpx.New(http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "文件超过 20 MiB 上限")
	}

	charset := "UTF-8"
	text := ""
	var err error
	if epub {
		text, err = extractEpub(data)
	} else {
		charset, err = detectEncoding(data, encoding)
		if err == nil {
			text, err = decodeText(data, charset)
		}
	}
	if err != nil {
		return SourceView{}, err
	}
	text = normalizeText(text)
	if strings.TrimSpace(text) == "" {
		return SourceView{}, httpx.BadRequest("EMPTY_FILE", "文件没有有效文本")
	}

	_, found, err := s.repo.findByBook(ctx, bookID)
	if err != nil {
		return SourceView{}, err
	}
	if found && !replace {
		return SourceView{}, httpx.Conflict("IMPORT_EXISTS", "已导入过原文，确认替换后才能重新导入")
	}

	if err := s.texts.writeOriginal(bookID, data); err != nil {
		return SourceView{}, httpx.New(http.StatusInternalServerError, "TEXT_WRITE_FAILED", "原文文件写入失败")
	}
	if err := s.texts.writeWorking(bookID, text); err != nil {
		return SourceView{}, httpx.New(http.StatusInternalServerError, "TEXT_WRITE_FAILED", "原文文件写入失败")
	}

	source := sourceRow{
		ID:         uuid.NewString(),
		BookID:     bookID,
		Filename:   filename,
		Encoding:   charset,
		ByteSize:   int64(len(data)),
		CharCount:  countCharacters(text),
		ContentSHA: sha256Hex(text),
		Cleaned:    false,
		ImportedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if found {
		err = s.repo.replace(ctx, source)
	} else {
		err = s.repo.insert(ctx, source)
	}
	if err != nil {
		if strings.Contains(strings.ToUpper(err.Error()), "UNIQUE CONSTRAINT") {
			return SourceView{}, httpx.Conflict("IMPORT_EXISTS", "已导入过原文，确认替换后才能重新导入")
		}
		return SourceView{}, err
	}
	return toView(source, preview(text)), nil
}

func (s *Service) Source(ctx context.Context, bookID string) (SourceView, error) {
	source, found, err := s.repo.findByBook(ctx, bookID)
	if err != nil {
		return SourceView{}, err
	}
	if !found {
		return SourceView{}, httpx.NotFound("NO_SOURCE", "这本书还没有导入原文")
	}
	working, err := s.texts.readWorking(bookID)
	if err != nil {
		return SourceView{}, httpx.New(http.StatusInternalServerError, "TEXT_UNREADABLE", "原文文件读取失败")
	}
	return toView(source, preview(string(working))), nil
}

func toView(source sourceRow, preview string) SourceView {
	return SourceView{
		ID:        source.ID,
		BookID:    source.BookID,
		Filename:  source.Filename,
		Encoding:  source.Encoding,
		ByteSize:  source.ByteSize,
		CharCount: source.CharCount,
		Cleaned:   source.Cleaned,
		Split:     source.SplitAt != nil,
		CreatedAt: source.ImportedAt,
		Preview:   preview,
	}
}

func preview(text string) string {
	runes := []rune(text)
	if len(runes) > 500 {
		runes = runes[:500]
	}
	return string(runes)
}

func sha256Hex(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}
