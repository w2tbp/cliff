package trinovel

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"cliff/internal/store"
)

type repository struct {
	db *store.DB
}

const novelSelect = `
	SELECT id, protagonist, words_json, fragment_id, fragment_content, content, created_at, updated_at
	FROM three_word_novels`

func (r *repository) listByOwner(ctx context.Context, ownerID string) ([]Novel, error) {
	rows, err := r.db.QueryContext(ctx,
		novelSelect+" WHERE owner_id = $1 ORDER BY created_at DESC, row_seq DESC", ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	novels := make([]Novel, 0)
	for rows.Next() {
		novel, err := scanNovel(rows)
		if err != nil {
			return nil, err
		}
		novels = append(novels, novel)
	}
	return novels, rows.Err()
}

func (r *repository) find(ctx context.Context, ownerID, id string) (Novel, bool, error) {
	novel, err := scanNovel(r.db.QueryRowContext(ctx,
		novelSelect+" WHERE id = $1 AND owner_id = $2", id, ownerID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Novel{}, false, nil
		}
		return Novel{}, false, err
	}
	return novel, true, nil
}

func (r *repository) exists(ctx context.Context, id string) (bool, error) {
	var count int
	if err := r.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM three_word_novels WHERE id = $1", id).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *repository) insert(ctx context.Context, ownerID string, novel Novel) error {
	words, err := json.Marshal(novel.Words)
	if err != nil {
		return err
	}
	var fragmentID, fragmentContent any
	if novel.Fragment != nil {
		fragmentID = novel.Fragment.ID
		fragmentContent = novel.Fragment.Content
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO three_word_novels(id, owner_id, protagonist, words_json, fragment_id, fragment_content, content, created_at, updated_at, created_by, updated_by)
		VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)`,
		novel.ID, ownerID, novel.Protagonist, string(words), fragmentID, fragmentContent,
		novel.Content, novel.CreatedAt, novel.UpdatedAt, ownerID)
	return err
}

func (r *repository) updateContent(ctx context.Context, ownerID, id, content, updatedAt string) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
		UPDATE three_word_novels SET content = $1, updated_at = $2, updated_by = $4
		WHERE id = $3 AND owner_id = $4`,
		content, updatedAt, id, ownerID)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *repository) delete(ctx context.Context, ownerID, id string) (bool, error) {
	result, err := r.db.ExecContext(ctx,
		"DELETE FROM three_word_novels WHERE id = $1 AND owner_id = $2", id, ownerID)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanNovel(row rowScanner) (Novel, error) {
	var novel Novel
	var words string
	var fragmentID, fragmentContent sql.NullString
	if err := row.Scan(&novel.ID, &novel.Protagonist, &words, &fragmentID, &fragmentContent,
		&novel.Content, &novel.CreatedAt, &novel.UpdatedAt); err != nil {
		return Novel{}, err
	}
	if err := json.Unmarshal([]byte(words), &novel.Words); err != nil {
		return Novel{}, err
	}
	if novel.Words == nil {
		novel.Words = []string{}
	}
	if fragmentID.Valid && fragmentContent.Valid {
		novel.Fragment = &Fragment{ID: fragmentID.String, Content: fragmentContent.String}
	}
	return novel, nil
}
