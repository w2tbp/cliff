package inspiration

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

const inspirationSelect = `
	SELECT id, content, tags_json, created_at, updated_at FROM inspirations`

func (r *repository) listByOwner(ctx context.Context, ownerID string) ([]Inspiration, error) {
	rows, err := r.db.QueryContext(ctx,
		inspirationSelect+" WHERE owner_id = $1 ORDER BY updated_at DESC, row_seq DESC", ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Inspiration, 0)
	for rows.Next() {
		item, err := scanInspiration(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *repository) randomByOwner(ctx context.Context, ownerID string) (*Inspiration, error) {
	item, err := scanInspiration(r.db.QueryRowContext(ctx,
		inspirationSelect+" WHERE owner_id = $1 ORDER BY random() LIMIT 1", ownerID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &item, nil
}

func (r *repository) find(ctx context.Context, ownerID, id string) (Inspiration, bool, error) {
	item, err := scanInspiration(r.db.QueryRowContext(ctx,
		inspirationSelect+" WHERE id = $1 AND owner_id = $2", id, ownerID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Inspiration{}, false, nil
		}
		return Inspiration{}, false, err
	}
	return item, true, nil
}

func (r *repository) exists(ctx context.Context, id string) (bool, error) {
	var count int
	if err := r.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM inspirations WHERE id = $1", id).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *repository) insert(ctx context.Context, ownerID string, item Inspiration) error {
	tags, err := json.Marshal(item.Tags)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO inspirations(id, owner_id, content, tags_json, created_at, updated_at, created_by, updated_by)
		VALUES($1, $2, $3, $4, $5, $6, $7, $7)`,
		item.ID, ownerID, item.Content, string(tags), item.CreatedAt, item.UpdatedAt, ownerID)
	return err
}

func (r *repository) update(ctx context.Context, ownerID string, item Inspiration) (bool, error) {
	tags, err := json.Marshal(item.Tags)
	if err != nil {
		return false, err
	}
	result, err := r.db.ExecContext(ctx, `
		UPDATE inspirations SET content = $1, tags_json = $2, updated_at = $3, updated_by = $4
		WHERE id = $5 AND owner_id = $6`,
		item.Content, string(tags), item.UpdatedAt, ownerID, item.ID, ownerID)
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
		"DELETE FROM inspirations WHERE id = $1 AND owner_id = $2", id, ownerID)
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

func scanInspiration(row rowScanner) (Inspiration, error) {
	var item Inspiration
	var tags string
	if err := row.Scan(&item.ID, &item.Content, &tags, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return Inspiration{}, err
	}
	if err := json.Unmarshal([]byte(tags), &item.Tags); err != nil {
		return Inspiration{}, err
	}
	if item.Tags == nil {
		item.Tags = []string{}
	}
	return item, nil
}
