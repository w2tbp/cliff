package manuscript

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"unicode/utf8"

	"cliff/internal/httpx"
	"cliff/internal/store"
)

const previewBytes = 4096

type textStore struct {
	db *store.DB
}

func newTextStore(db *store.DB) textStore {
	return textStore{db: db}
}

// upsertTx 与来源元数据在同一事务内写入原文与工作文本。
func (t textStore) upsertTx(ctx context.Context, tx *sql.Tx, bookID string,
	original, working []byte, updatedAt, actorID string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO source_texts(book_id, original, working, updated_at, created_at, created_by, updated_by)
		VALUES($1, $2, $3, $4, $4, NULLIF($5, ''), NULLIF($5, ''))
		ON CONFLICT(book_id) DO UPDATE SET
			original = excluded.original,
			working = excluded.working,
			updated_at = excluded.updated_at,
			updated_by = excluded.updated_by`,
		bookID, original, working, updatedAt, actorID)
	return err
}

func (t textStore) updateWorkingTx(ctx context.Context, tx *sql.Tx, bookID string,
	working []byte, updatedAt, actorID string) error {
	result, err := tx.ExecContext(ctx, `
		UPDATE source_texts SET working = $2, updated_at = $3, updated_by = NULLIF($4, '')
		WHERE book_id = $1`,
		bookID, working, updatedAt, actorID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return httpx.New(http.StatusInternalServerError, "TEXT_UNREADABLE", "原文不存在，请重新导入")
	}
	return nil
}

func (t textStore) readWorking(ctx context.Context, bookID string) ([]byte, error) {
	var data []byte
	err := t.db.QueryRowContext(ctx, "SELECT working FROM source_texts WHERE book_id = $1", bookID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.New(http.StatusInternalServerError, "TEXT_UNREADABLE", "原文不存在，请重新导入")
	}
	if err != nil {
		return nil, err
	}
	return data, nil
}

// readWorkingPrefix 只读取预览所需的前缀，避免列表接口搬运整本原文。
func (t textStore) readWorkingPrefix(ctx context.Context, bookID string, limit int) ([]byte, error) {
	var data []byte
	err := t.db.QueryRowContext(ctx,
		"SELECT substr(working, 1, $2) FROM source_texts WHERE book_id = $1",
		bookID, limit).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.New(http.StatusInternalServerError, "TEXT_UNREADABLE", "原文不存在，请重新导入")
	}
	if err != nil {
		return nil, err
	}
	return trimIncompleteUTF8(data), nil
}

// readWorkingRange 用 SQL substr 按 UTF-8 字节偏移截取章节，避免把整本工作文本
// 传到应用层；返回值包含工作文本总字节数，便于调用方校验偏移。
func (t textStore) readWorkingRange(ctx context.Context, bookID string, start, end int) ([]byte, int, error) {
	var (
		size    int
		inRange bool
		data    []byte
	)
	err := t.db.QueryRowContext(ctx, `
		SELECT octet_length(working),
		       ($2 >= 0 AND $3 >= $2 AND $3 <= octet_length(working)),
		       CASE WHEN $2 >= 0 AND $3 >= $2 AND $3 <= octet_length(working)
		            THEN substr(working, $2 + 1, $3 - $2) END
		FROM source_texts WHERE book_id = $1`, bookID, start, end).Scan(&size, &inRange, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, httpx.New(http.StatusInternalServerError, "TEXT_UNREADABLE", "原文不存在，请重新导入")
	}
	if err != nil {
		return nil, 0, err
	}
	if !inRange || !utf8.Valid(data) {
		return nil, size, httpx.New(http.StatusInternalServerError, "TEXT_OUT_OF_SYNC", "章节边界与原文不一致，请重新切分")
	}
	return data, size, nil
}

func trimIncompleteUTF8(data []byte) []byte {
	for len(data) > 0 && !utf8.Valid(data) {
		data = data[:len(data)-1]
	}
	return data
}
