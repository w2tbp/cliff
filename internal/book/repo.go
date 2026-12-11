package book

import (
	"context"
	"database/sql"
	"errors"

	"cliff/internal/store"
)

type repository struct {
	db *store.DB
}

const bookSelect = `
	SELECT b.id, b.title, b.author, b.created_at,
	       CASE
	         WHEN s.book_id IS NULL THEN 'empty'
	         WHEN EXISTS (SELECT 1 FROM chapters c WHERE c.book_id = b.id) THEN 'ready'
	         ELSE 'imported'
	       END AS status
	FROM books b
	LEFT JOIN sources s ON s.book_id = b.id`

func (r *repository) listByOwner(ctx context.Context, ownerID string) ([]Book, error) {
	rows, err := r.db.QueryContext(ctx, bookSelect+" WHERE b.owner_id = $1 ORDER BY b.created_at DESC, b.id", ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	books := make([]Book, 0)
	for rows.Next() {
		book, err := scanBook(rows)
		if err != nil {
			return nil, err
		}
		books = append(books, book)
	}
	return books, rows.Err()
}

func (r *repository) findByOwner(ctx context.Context, ownerID, bookID string) (Book, bool, error) {
	row := r.db.QueryRowContext(ctx, bookSelect+" WHERE b.id = $1 AND b.owner_id = $2", bookID, ownerID)
	book, err := scanBook(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Book{}, false, nil
		}
		return Book{}, false, err
	}
	return book, true, nil
}

func (r *repository) exists(ctx context.Context, bookID string) (bool, error) {
	var count int
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM books WHERE id = $1", bookID).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *repository) insert(ctx context.Context, ownerID string, book Book) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO books(id, owner_id, title, author, created_at, updated_at, created_by, updated_by)
		VALUES($1, $2, $3, $4, $5, $6, $7, $8)`,
		book.ID, ownerID, book.Title, book.Author, book.CreatedAt, book.CreatedAt, ownerID, ownerID)
	return err
}

func (r *repository) delete(ctx context.Context, bookID string) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM analysis_cache WHERE book_id = $1", bookID); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, "DELETE FROM books WHERE id = $1", bookID)
	return err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanBook(row rowScanner) (Book, error) {
	var book Book
	err := row.Scan(&book.ID, &book.Title, &book.Author, &book.CreatedAt, &book.Status)
	return book, err
}
