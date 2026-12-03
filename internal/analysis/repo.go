package analysis

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"cliff/internal/store"
)

type repository struct {
	db *store.DB
}

const taskSelect = `SELECT id, book_id, status, model, prompt_version, budget, estimate,
	total_chapters, done_chapters, failed_chapters, input_tokens, output_tokens, cost,
	error, created_at, updated_at FROM analysis_tasks`

func scanTask(row interface{ Scan(...any) error }) (taskRow, error) {
	var task taskRow
	err := row.Scan(&task.ID, &task.BookID, &task.Status, &task.Model, &task.PromptVersion,
		&task.Budget, &task.Estimate, &task.TotalChapters, &task.DoneChapters,
		&task.FailedChapters, &task.InputTokens, &task.OutputTokens, &task.Cost,
		&task.Error, &task.CreatedAt, &task.UpdatedAt)
	return task, err
}

func (r *repository) insertTask(ctx context.Context, task taskRow, ownerID string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO analysis_tasks(id, book_id, owner_id, status, model, prompt_version, budget,
			estimate, total_chapters, done_chapters, failed_chapters, input_tokens, output_tokens,
			cost, error, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		task.ID, task.BookID, ownerID, task.Status, task.Model, task.PromptVersion, task.Budget,
		task.Estimate, task.TotalChapters, task.DoneChapters, task.FailedChapters,
		task.InputTokens, task.OutputTokens, task.Cost, task.Error, task.CreatedAt, task.UpdatedAt)
	return err
}

func (r *repository) updateTaskProgress(ctx context.Context, task taskRow) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE analysis_tasks SET status = ?, done_chapters = ?, failed_chapters = ?,
			input_tokens = ?, output_tokens = ?, cost = ?, error = ?, updated_at = ?
		WHERE id = ?`,
		task.Status, task.DoneChapters, task.FailedChapters, task.InputTokens,
		task.OutputTokens, task.Cost, task.Error, task.UpdatedAt, task.ID)
	return err
}

func (r *repository) findTask(ctx context.Context, bookID, taskID string) (taskRow, bool, error) {
	task, err := scanTask(r.db.QueryRowContext(ctx, taskSelect+" WHERE id = ? AND book_id = ?", taskID, bookID))
	if errors.Is(err, sql.ErrNoRows) {
		return taskRow{}, false, nil
	}
	return task, err == nil, err
}

func (r *repository) latestTask(ctx context.Context, bookID string) (taskRow, bool, error) {
	task, err := scanTask(r.db.QueryRowContext(ctx,
		taskSelect+" WHERE book_id = ? ORDER BY created_at DESC, rowid DESC LIMIT 1", bookID))
	if errors.Is(err, sql.ErrNoRows) {
		return taskRow{}, false, nil
	}
	return task, err == nil, err
}

const chapterAnalysisSelect = `SELECT id, task_id, book_id, chapter_id, chapter_sha, status,
	attempts, cached, cache_key, result_json, raw_response, history_json, input_tokens,
	output_tokens, elapsed_ms, error, updated_at FROM chapter_analyses`

func scanChapterAnalysis(row interface{ Scan(...any) error }) (chapterAnalysisRow, error) {
	var analysis chapterAnalysisRow
	err := row.Scan(&analysis.ID, &analysis.TaskID, &analysis.BookID, &analysis.ChapterID,
		&analysis.ChapterSHA, &analysis.Status, &analysis.Attempts, &analysis.Cached,
		&analysis.CacheKey, &analysis.ResultJSON, &analysis.RawResponse, &analysis.HistoryJSON,
		&analysis.InputTokens, &analysis.OutputTokens, &analysis.ElapsedMS, &analysis.Error,
		&analysis.UpdatedAt)
	return analysis, err
}

func (r *repository) insertChapterAnalysis(ctx context.Context, row chapterAnalysisRow) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO chapter_analyses(id, task_id, book_id, chapter_id, chapter_sha, status,
			attempts, cached, cache_key, result_json, raw_response, history_json, input_tokens,
			output_tokens, elapsed_ms, error, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		row.ID, row.TaskID, row.BookID, row.ChapterID, row.ChapterSHA, row.Status,
		row.Attempts, row.Cached, row.CacheKey, row.ResultJSON, row.RawResponse, row.HistoryJSON,
		row.InputTokens, row.OutputTokens, row.ElapsedMS, row.Error, row.UpdatedAt)
	return err
}

func (r *repository) updateChapterAnalysis(ctx context.Context, row chapterAnalysisRow) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE chapter_analyses SET chapter_sha = ?, status = ?, attempts = ?, cached = ?,
			cache_key = ?, result_json = ?, raw_response = ?, history_json = ?, input_tokens = ?,
			output_tokens = ?, elapsed_ms = ?, error = ?, updated_at = ?
		WHERE id = ?`,
		row.ChapterSHA, row.Status, row.Attempts, row.Cached, row.CacheKey, row.ResultJSON,
		row.RawResponse, row.HistoryJSON, row.InputTokens, row.OutputTokens, row.ElapsedMS,
		row.Error, row.UpdatedAt, row.ID)
	return err
}

func (r *repository) findChapterAnalysis(ctx context.Context, taskID, chapterID string) (chapterAnalysisRow, bool, error) {
	row, err := scanChapterAnalysis(r.db.QueryRowContext(ctx,
		chapterAnalysisSelect+" WHERE task_id = ? AND chapter_id = ?", taskID, chapterID))
	if errors.Is(err, sql.ErrNoRows) {
		return chapterAnalysisRow{}, false, nil
	}
	return row, err == nil, err
}

func (r *repository) listChapterAnalyses(ctx context.Context, taskID string) ([]chapterAnalysisRow, error) {
	rows, err := r.db.QueryContext(ctx, chapterAnalysisSelect+" WHERE task_id = ?", taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]chapterAnalysisRow, 0)
	for rows.Next() {
		row, err := scanChapterAnalysis(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

// latestSuccessfulAnalyses 返回每章最新一次成功分析（不限任务）。
func (r *repository) latestSuccessfulAnalyses(ctx context.Context, bookID string) ([]chapterAnalysisRow, error) {
	rows, err := r.db.QueryContext(ctx, chapterAnalysisSelect+`
		WHERE book_id = ? AND status IN ('SUCCEEDED', 'CACHED')
		ORDER BY updated_at DESC, rowid DESC`, bookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := make(map[string]struct{})
	result := make([]chapterAnalysisRow, 0)
	for rows.Next() {
		row, err := scanChapterAnalysis(rows)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[row.ChapterID]; ok {
			continue
		}
		seen[row.ChapterID] = struct{}{}
		result = append(result, row)
	}
	return result, rows.Err()
}

func (r *repository) getCache(ctx context.Context, key string) (string, bool, error) {
	var result string
	err := r.db.QueryRowContext(ctx, "SELECT result_json FROM analysis_cache WHERE cache_key = ?", key).Scan(&result)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return result, err == nil, err
}

func (r *repository) putCache(ctx context.Context, key, bookID, result, createdAt string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO analysis_cache(cache_key, book_id, result_json, created_at) VALUES(?, ?, ?, ?)
		ON CONFLICT(cache_key) DO UPDATE SET result_json = excluded.result_json`,
		key, bookID, result, createdAt)
	return err
}

const sceneSelect = `SELECT id, book_id, ordinal, title, type, segments_json, analysis_json,
	source_sha, created_at FROM scenes`

func scanScene(row interface{ Scan(...any) error }) (sceneRow, error) {
	var scene sceneRow
	err := row.Scan(&scene.ID, &scene.BookID, &scene.Ordinal, &scene.Title, &scene.Type,
		&scene.SegmentsJSON, &scene.AnalysisJSON, &scene.SourceSHA, &scene.CreatedAt)
	return scene, err
}

func (r *repository) listScenes(ctx context.Context, bookID string) ([]sceneRow, error) {
	rows, err := r.db.QueryContext(ctx, sceneSelect+" WHERE book_id = ? ORDER BY ordinal", bookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]sceneRow, 0)
	for rows.Next() {
		scene, err := scanScene(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, scene)
	}
	return result, rows.Err()
}

func (r *repository) findScene(ctx context.Context, bookID, sceneID string) (sceneRow, bool, error) {
	scene, err := scanScene(r.db.QueryRowContext(ctx, sceneSelect+" WHERE id = ? AND book_id = ?", sceneID, bookID))
	if errors.Is(err, sql.ErrNoRows) {
		return sceneRow{}, false, nil
	}
	return scene, err == nil, err
}

func (r *repository) rebuildScenes(ctx context.Context, bookID string, replaced []string,
	newScenes, preserved []sceneRow) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if len(replaced) > 0 {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(replaced)), ",")
		args := make([]any, 0, len(replaced)+1)
		args = append(args, bookID)
		for _, id := range replaced {
			args = append(args, id)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM scenes WHERE book_id = ? AND id IN ("+placeholders+")", args...); err != nil {
			return err
		}
	}
	for _, scene := range preserved {
		if _, err := tx.ExecContext(ctx, "UPDATE scenes SET ordinal = ? WHERE id = ?", scene.Ordinal, scene.ID); err != nil {
			return err
		}
	}
	for _, scene := range newScenes {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO scenes(id, book_id, ordinal, title, type, segments_json, analysis_json, source_sha, created_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			scene.ID, scene.BookID, scene.Ordinal, scene.Title, scene.Type, scene.SegmentsJSON,
			scene.AnalysisJSON, scene.SourceSHA, scene.CreatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *repository) getEdit(ctx context.Context, sceneID string) (string, string, bool, error) {
	var overrides, baseSHA string
	err := r.db.QueryRowContext(ctx,
		"SELECT overrides_json, base_source_sha FROM scene_edits WHERE scene_id = ?", sceneID).
		Scan(&overrides, &baseSHA)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	return overrides, baseSHA, err == nil, err
}

func (r *repository) putEdit(ctx context.Context, sceneID, overrides, baseSHA, editedAt string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO scene_edits(scene_id, overrides_json, base_source_sha, edited_at) VALUES(?, ?, ?, ?)
		ON CONFLICT(scene_id) DO UPDATE SET overrides_json = excluded.overrides_json,
			base_source_sha = excluded.base_source_sha, edited_at = excluded.edited_at`,
		sceneID, overrides, baseSHA, editedAt)
	return err
}

func (r *repository) deleteEdit(ctx context.Context, sceneID string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM scene_edits WHERE scene_id = ?", sceneID)
	return err
}
