package storyboard

import (
	"context"
	"database/sql"
	"errors"

	"cliff/internal/store"
)

type repository struct {
	db *store.DB
}

const taskSelect = `SELECT id, book_id, owner_id, status, model, prompt_version, budget, estimate,
	total_scenes, done_scenes, input_tokens, output_tokens, cost, source_sha, result_json,
	raw_response, error, created_at, updated_at FROM storyboard_tasks`

func scanTask(row interface{ Scan(...any) error }) (taskRow, error) {
	var task taskRow
	err := row.Scan(&task.ID, &task.BookID, &task.OwnerID, &task.Status, &task.Model, &task.PromptVersion,
		&task.Budget, &task.Estimate, &task.TotalScenes, &task.DoneScenes, &task.InputTokens,
		&task.OutputTokens, &task.Cost, &task.SourceSHA, &task.ResultJSON, &task.RawResponse,
		&task.Error, &task.CreatedAt, &task.UpdatedAt)
	return task, err
}

func (r *repository) insertTask(ctx context.Context, task taskRow) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO storyboard_tasks(id, book_id, owner_id, status, model, prompt_version, budget,
			estimate, total_scenes, done_scenes, input_tokens, output_tokens, cost, source_sha,
			result_json, raw_response, error, created_at, updated_at, created_by, updated_by)
		VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19,
			NULLIF($3, ''), NULLIF($3, ''))`,
		task.ID, task.BookID, task.OwnerID, task.Status, task.Model, task.PromptVersion, task.Budget,
		task.Estimate, task.TotalScenes, task.DoneScenes, task.InputTokens, task.OutputTokens,
		task.Cost, task.SourceSHA, task.ResultJSON, task.RawResponse, task.Error,
		task.CreatedAt, task.UpdatedAt)
	return err
}

func (r *repository) updateTask(ctx context.Context, task taskRow) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE storyboard_tasks SET status = $1, done_scenes = $2, input_tokens = $3, output_tokens = $4,
			cost = $5, source_sha = $6, result_json = $7, raw_response = $8, error = $9, updated_at = $10,
			updated_by = NULLIF($11, '')
		WHERE id = $12`,
		task.Status, task.DoneScenes, task.InputTokens, task.OutputTokens, task.Cost,
		task.SourceSHA, task.ResultJSON, task.RawResponse, task.Error, task.UpdatedAt,
		task.OwnerID, task.ID)
	return err
}

func (r *repository) findTask(ctx context.Context, bookID, taskID string) (taskRow, bool, error) {
	task, err := scanTask(r.db.QueryRowContext(ctx, taskSelect+" WHERE id = $1 AND book_id = $2", taskID, bookID))
	if errors.Is(err, sql.ErrNoRows) {
		return taskRow{}, false, nil
	}
	return task, err == nil, err
}

func (r *repository) latestTask(ctx context.Context, bookID string) (taskRow, bool, error) {
	task, err := scanTask(r.db.QueryRowContext(ctx,
		taskSelect+" WHERE book_id = $1 ORDER BY created_at DESC, row_seq DESC LIMIT 1", bookID))
	if errors.Is(err, sql.ErrNoRows) {
		return taskRow{}, false, nil
	}
	return task, err == nil, err
}

func (r *repository) latestBoard(ctx context.Context, bookID string) (taskRow, bool, error) {
	task, err := scanTask(r.db.QueryRowContext(ctx,
		taskSelect+" WHERE book_id = $1 AND status = $2 AND result_json != '' ORDER BY created_at DESC, row_seq DESC LIMIT 1",
		bookID, TaskSucceeded))
	if errors.Is(err, sql.ErrNoRows) {
		return taskRow{}, false, nil
	}
	return task, err == nil, err
}

func (r *repository) getEdit(ctx context.Context, bookID string) (editRow, bool, error) {
	var edit editRow
	err := r.db.QueryRowContext(ctx,
		`SELECT book_id, base_task_id, result_json, edited_at FROM storyboard_edits WHERE book_id = $1`,
		bookID).Scan(&edit.BookID, &edit.BaseTaskID, &edit.ResultJSON, &edit.EditedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return editRow{}, false, nil
	}
	return edit, err == nil, err
}

func (r *repository) putEdit(ctx context.Context, edit editRow, actorID string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO storyboard_edits(book_id, base_task_id, result_json, edited_at,
			created_at, updated_at, created_by, updated_by)
		VALUES($1, $2, $3, $4, $4, $4, NULLIF($5, ''), NULLIF($5, ''))
		ON CONFLICT(book_id) DO UPDATE SET
			base_task_id = excluded.base_task_id,
			result_json = excluded.result_json,
			edited_at = excluded.edited_at,
			updated_at = excluded.updated_at,
			updated_by = excluded.updated_by`,
		edit.BookID, edit.BaseTaskID, edit.ResultJSON, edit.EditedAt, actorID)
	return err
}

func (r *repository) deleteEdit(ctx context.Context, bookID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM storyboard_edits WHERE book_id = $1`, bookID)
	return err
}
