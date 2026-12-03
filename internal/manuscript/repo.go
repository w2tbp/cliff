package manuscript

import (
	"context"
	"database/sql"
	"errors"

	"cliff/internal/store"
)

type sourceRow struct {
	ID         string
	BookID     string
	Filename   string
	Encoding   string
	ByteSize   int64
	CharCount  int
	ContentSHA string
	Cleaned    bool
	SplitAt    *string
	ImportedAt string
}

type repository struct {
	db *store.DB
}

func (r *repository) findByBook(ctx context.Context, bookID string) (sourceRow, bool, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, book_id, filename, encoding, byte_size, char_count, content_sha, cleaned, split_at, imported_at
		FROM sources WHERE book_id = ?`, bookID)
	var source sourceRow
	var cleaned int
	var splitAt sql.NullString
	err := row.Scan(&source.ID, &source.BookID, &source.Filename, &source.Encoding, &source.ByteSize,
		&source.CharCount, &source.ContentSHA, &cleaned, &splitAt, &source.ImportedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return sourceRow{}, false, nil
		}
		return sourceRow{}, false, err
	}
	source.Cleaned = cleaned == 1
	if splitAt.Valid {
		value := splitAt.String
		source.SplitAt = &value
	}
	return source, true, nil
}

func (r *repository) insert(ctx context.Context, source sourceRow) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO sources(id, book_id, filename, encoding, byte_size, char_count, content_sha, cleaned, split_at, imported_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		source.ID, source.BookID, source.Filename, source.Encoding, source.ByteSize, source.CharCount,
		source.ContentSHA, boolToInt(source.Cleaned), source.SplitAt, source.ImportedAt)
	return err
}

// replace 在单事务内清空旧来源与章节后写入新来源。
func (r *repository) replace(ctx context.Context, source sourceRow) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM chapters WHERE book_id = ?", source.BookID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sources WHERE book_id = ?", source.BookID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sources(id, book_id, filename, encoding, byte_size, char_count, content_sha, cleaned, split_at, imported_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		source.ID, source.BookID, source.Filename, source.Encoding, source.ByteSize, source.CharCount,
		source.ContentSHA, boolToInt(source.Cleaned), source.SplitAt, source.ImportedAt); err != nil {
		return err
	}
	return tx.Commit()
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
