package com.cliff.analysis.infrastructure;

import com.cliff.analysis.domain.AnalysisAiResult;
import com.cliff.analysis.domain.AnalysisChapter;
import com.cliff.analysis.domain.AnalysisEdit;
import com.cliff.analysis.domain.AnalysisTask;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Repository;

@Repository
public class AnalysisRepository {
    private final JdbcTemplate jdbc;

    public AnalysisRepository(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    public void markRunningAsInterrupted(String now) {
        jdbc.update("UPDATE analysis_tasks SET status = 'interrupted', updated_at = ? WHERE status = 'running'", now);
    }

    public List<String> runningTaskIds(String bookId) {
        return jdbc.query("SELECT id FROM analysis_tasks WHERE book_id = ? AND status = 'running'",
                (row, index) -> row.getString("id"), bookId);
    }

    public void insertTask(String id, String bookId, String ownerId, String model, String promptVersion,
                           Double budget, double estimate, int totalChapters, String now) {
        jdbc.update("INSERT INTO analysis_tasks(id, book_id, owner_id, status, model, prompt_version, budget, "
                        + "estimate, total_chapters, created_at, updated_at) "
                        + "VALUES (?, ?, ?, 'running', ?, ?, ?, ?, ?, ?, ?)",
                id, bookId, ownerId, model, promptVersion, budget, estimate, totalChapters, now, now);
    }

    public void insertChapter(String taskId, String bookId, String chapterId, int position, String title,
                              String cacheKey, String now) {
        jdbc.update("INSERT INTO chapter_analyses(id, task_id, book_id, chapter_id, position, title, status, "
                        + "cache_key, updated_at) VALUES (?, ?, ?, ?, ?, ?, 'pending', ?, ?)",
                UUID.randomUUID().toString(), taskId, bookId, chapterId, position, title, cacheKey, now);
    }

    public Optional<String> latestTaskId(String bookId) {
        return jdbc.query("SELECT id FROM analysis_tasks WHERE book_id = ? ORDER BY created_at DESC, id LIMIT 1",
                (row, index) -> row.getString("id"), bookId).stream().findFirst();
    }

    public Optional<AnalysisTask> findTask(String bookId, String taskId) {
        return jdbc.query("SELECT * FROM analysis_tasks WHERE id = ? AND book_id = ?",
                AnalysisRepository::mapTask, taskId, bookId).stream().findFirst();
    }

    public Optional<AnalysisTask> findTaskByTaskId(String taskId) {
        return jdbc.query("SELECT * FROM analysis_tasks WHERE id = ?", AnalysisRepository::mapTask, taskId)
                .stream().findFirst();
    }

    public String taskOwner(String taskId) {
        return jdbc.queryForObject("SELECT owner_id FROM analysis_tasks WHERE id = ?", String.class, taskId);
    }

    public List<AnalysisChapter> chapters(String taskId, String bookId) {
        return jdbc.query("SELECT * FROM chapter_analyses WHERE task_id = ? AND book_id = ? ORDER BY position",
                AnalysisRepository::mapChapter, taskId, bookId);
    }

    public void cancel(String taskId, String now) {
        jdbc.update("UPDATE analysis_tasks SET status = 'cancelled', updated_at = ? "
                + "WHERE id = ? AND status = 'running'", now, taskId);
    }

    public void resetFailed(String taskId, String now) {
        jdbc.update("UPDATE chapter_analyses SET status = 'pending', error = '', updated_at = ? "
                + "WHERE task_id = ? AND status = 'failed'", now, taskId);
        jdbc.update("UPDATE analysis_tasks SET status = 'running', error = '', failed_chapters = 0, "
                + "updated_at = ? WHERE id = ?", now, taskId);
    }

    public void addUsage(String taskId, int inputTokens, int outputTokens, double cost, String now) {
        jdbc.update("UPDATE analysis_tasks SET input_tokens = input_tokens + ?, "
                        + "output_tokens = output_tokens + ?, cost = cost + ?, updated_at = ? WHERE id = ?",
                inputTokens, outputTokens, cost, now, taskId);
    }

    public void finish(String taskId, String status, String error, String now) {
        jdbc.update("UPDATE analysis_tasks SET status = ?, error = ?, updated_at = ? WHERE id = ?",
                status, error, now, taskId);
    }

    public double cost(String taskId) {
        return jdbc.queryForObject("SELECT cost FROM analysis_tasks WHERE id = ?", Double.class, taskId);
    }

    public int failedCount(String taskId) {
        return jdbc.queryForObject("SELECT COUNT(*) FROM chapter_analyses WHERE task_id = ? AND status = 'failed'",
                Integer.class, taskId);
    }

    public Optional<String> cachedResult(String cacheKey) {
        return jdbc.query("SELECT result_json FROM analysis_cache WHERE cache_key = ?",
                (row, index) -> row.getString("result_json"), cacheKey).stream().findFirst();
    }

    public void markDone(AnalysisChapter chapter, String resultJson, String rawBody, int inputTokens, int outputTokens,
                         long elapsedMs, boolean cached, String contentSha, String now) {
        jdbc.update("UPDATE chapter_analyses SET status = 'done', result_json = ?, raw_response = ?, "
                        + "input_tokens = ?, output_tokens = ?, elapsed_ms = ?, cached = ?, error = '', "
                        + "content_sha = ?, updated_at = ? WHERE id = ?",
                resultJson, rawBody, inputTokens, outputTokens, elapsedMs, cached ? 1 : 0, contentSha, now,
                chapter.id());
        if (!cached) {
            jdbc.update("INSERT INTO analysis_cache(cache_key, result_json, created_at) VALUES (?, ?, ?) "
                    + "ON CONFLICT(cache_key) DO NOTHING", chapter.cacheKey(), resultJson, now);
        }
        jdbc.update("UPDATE analysis_tasks SET done_chapters = (SELECT COUNT(*) FROM chapter_analyses "
                + "WHERE task_id = ? AND status = 'done'), updated_at = ? WHERE id = ?", chapter.taskId(), now,
                chapter.taskId());
    }

    public void markFailed(AnalysisChapter chapter, String error, String now) {
        jdbc.update("UPDATE chapter_analyses SET status = 'failed', attempts = attempts + 1, error = ?, "
                + "updated_at = ? WHERE id = ?", error, now, chapter.id());
        jdbc.update("UPDATE analysis_tasks SET failed_chapters = (SELECT COUNT(*) FROM chapter_analyses "
                + "WHERE task_id = ? AND status = 'failed'), updated_at = ? WHERE id = ?", chapter.taskId(), now,
                chapter.taskId());
    }

    public void updateContentSha(String id, String contentSha) {
        jdbc.update("UPDATE chapter_analyses SET content_sha = ? WHERE id = ?", contentSha, id);
    }

    public Optional<AnalysisAiResult> latestAi(String bookId, String chapterId) {
        return jdbc.query("SELECT id, task_id, result_json, updated_at, content_sha FROM chapter_analyses "
                        + "WHERE book_id = ? AND chapter_id = ? AND status = 'done' "
                        + "ORDER BY updated_at DESC LIMIT 1",
                (row, index) -> new AnalysisAiResult(row.getString("id"), row.getString("task_id"),
                        row.getString("result_json"), row.getString("updated_at"), row.getString("content_sha")),
                bookId, chapterId).stream().findFirst();
    }

    public Optional<AnalysisEdit> edit(String bookId, String chapterId) {
        return jdbc.query("SELECT result_json, base_content_sha, edited_at FROM chapter_analysis_edits "
                        + "WHERE book_id = ? AND chapter_id = ?",
                (row, index) -> new AnalysisEdit(row.getString("result_json"), row.getString("base_content_sha"),
                        row.getString("edited_at")), bookId, chapterId).stream().findFirst();
    }

    public void upsertEdit(String chapterId, String bookId, String resultJson, String baseContentSha,
                           String baseUpdatedAt, String editedAt) {
        jdbc.update("INSERT INTO chapter_analysis_edits(chapter_id, book_id, result_json, base_content_sha, "
                        + "base_updated_at, edited_at) VALUES (?, ?, ?, ?, ?, ?) "
                        + "ON CONFLICT(chapter_id) DO UPDATE SET result_json = excluded.result_json, "
                        + "base_content_sha = excluded.base_content_sha, base_updated_at = excluded.base_updated_at, "
                        + "edited_at = excluded.edited_at",
                chapterId, bookId, resultJson, baseContentSha, baseUpdatedAt, editedAt);
    }

    public void deleteEdit(String bookId, String chapterId) {
        jdbc.update("DELETE FROM chapter_analysis_edits WHERE book_id = ? AND chapter_id = ?", bookId, chapterId);
    }

    public String bookOwner(String bookId) {
        return jdbc.queryForObject("SELECT owner_id FROM books WHERE id = ?", String.class, bookId);
    }

    private static AnalysisTask mapTask(ResultSet row, int index) throws SQLException {
        return new AnalysisTask(row.getString("id"), row.getString("book_id"), row.getString("status"),
                row.getString("model"), row.getString("prompt_version"), (Double) row.getObject("budget"),
                row.getDouble("estimate"), row.getInt("total_chapters"), row.getInt("done_chapters"),
                row.getInt("failed_chapters"), row.getInt("input_tokens"), row.getInt("output_tokens"),
                row.getDouble("cost"), row.getString("error"), row.getString("created_at"),
                row.getString("updated_at"));
    }

    private static AnalysisChapter mapChapter(ResultSet row, int index) throws SQLException {
        return new AnalysisChapter(row.getString("id"), row.getString("task_id"), row.getString("chapter_id"),
                row.getInt("position"), row.getString("title"), row.getString("status"), row.getInt("attempts"),
                row.getInt("cached") == 1, row.getString("cache_key"), row.getString("error"),
                row.getInt("input_tokens"), row.getInt("output_tokens"), row.getLong("elapsed_ms"),
                row.getString("result_json") != null);
    }
}
