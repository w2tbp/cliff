package com.cliff.storyboard.infrastructure;

import com.cliff.storyboard.domain.StoryboardTask;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.util.Optional;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Repository;

@Repository
public class StoryboardRepository {
    private final JdbcTemplate jdbc;

    public StoryboardRepository(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    public void markRunningAsInterrupted(String now) {
        jdbc.update("UPDATE storyboard_tasks SET status = 'interrupted', updated_at = ? WHERE status = 'running'", now);
    }

    public Optional<String> runningTaskId(String bookId) {
        return jdbc.query("SELECT id FROM storyboard_tasks WHERE book_id = ? AND status = 'running' "
                        + "ORDER BY created_at DESC LIMIT 1",
                (row, index) -> row.getString("id"), bookId)
                .stream().findFirst();
    }

    public void insert(String id, String bookId, String ownerId, String model, String promptVersion,
                       double estimate, Double budget, int totalCalls, String now) {
        jdbc.update("INSERT INTO storyboard_tasks(id, book_id, owner_id, status, model, prompt_version, estimate, "
                        + "budget, total_calls, created_at, updated_at) "
                        + "VALUES (?, ?, ?, 'running', ?, ?, ?, ?, ?, ?, ?)",
                id, bookId, ownerId, model, promptVersion, estimate, budget, totalCalls, now, now);
    }

    public Optional<StoryboardTask> find(String bookId, String taskId) {
        return jdbc.query("SELECT * FROM storyboard_tasks WHERE id = ? AND book_id = ?",
                StoryboardRepository::mapTask, taskId, bookId).stream().findFirst();
    }

    public Optional<StoryboardTask> findById(String taskId) {
        return jdbc.query("SELECT * FROM storyboard_tasks WHERE id = ?",
                StoryboardRepository::mapTask, taskId).stream().findFirst();
    }

    public Optional<StoryboardTask> latest(String bookId) {
        return jdbc.query("SELECT * FROM storyboard_tasks WHERE book_id = ? "
                        + "ORDER BY created_at DESC, id DESC LIMIT 1",
                StoryboardRepository::mapTask, bookId).stream().findFirst();
    }

    public Optional<StoryboardTask> latestBoard(String bookId) {
        return jdbc.query("SELECT * FROM storyboard_tasks WHERE book_id = ? AND status = 'completed' "
                        + "AND result_json IS NOT NULL ORDER BY created_at DESC, id DESC LIMIT 1",
                StoryboardRepository::mapTask, bookId).stream().findFirst();
    }

    public void cancel(String taskId, String now) {
        jdbc.update("UPDATE storyboard_tasks SET status = 'cancelled', updated_at = ? "
                + "WHERE id = ? AND status = 'running'", now, taskId);
    }

    public void progress(String taskId, int inputTokens, int outputTokens, double cost, String now) {
        jdbc.update("UPDATE storyboard_tasks SET done_calls = done_calls + 1, input_tokens = input_tokens + ?, "
                        + "output_tokens = output_tokens + ?, cost = ?, updated_at = ? WHERE id = ?",
                inputTokens, outputTokens, cost, now, taskId);
    }

    public void complete(String taskId, String resultJson, String rawJson, String sourceSha, String now) {
        jdbc.update("UPDATE storyboard_tasks SET status = 'completed', result_json = ?, raw_response = ?, "
                        + "source_sha = ?, error = '', updated_at = ? WHERE id = ?",
                resultJson, rawJson, sourceSha, now, taskId);
    }

    public void finish(String taskId, String status, String error, String now) {
        jdbc.update("UPDATE storyboard_tasks SET status = ?, error = ?, updated_at = ? WHERE id = ?",
                status, error, now, taskId);
    }

    public Optional<EditRow> edit(String bookId) {
        return jdbc.query("SELECT base_task_id, result_json, edited_at FROM storyboard_edits WHERE book_id = ?",
                (row, index) -> new EditRow(row.getString("base_task_id"), row.getString("result_json"),
                        row.getString("edited_at")), bookId).stream().findFirst();
    }

    public void upsertEdit(String bookId, String baseTaskId, String resultJson, String editedAt) {
        jdbc.update("INSERT INTO storyboard_edits(book_id, base_task_id, result_json, edited_at) "
                        + "VALUES (?, ?, ?, ?) ON CONFLICT(book_id) DO UPDATE SET base_task_id = excluded.base_task_id, "
                        + "result_json = excluded.result_json, edited_at = excluded.edited_at",
                bookId, baseTaskId, resultJson, editedAt);
    }

    public void deleteEdit(String bookId) {
        jdbc.update("DELETE FROM storyboard_edits WHERE book_id = ?", bookId);
    }

    private static StoryboardTask mapTask(ResultSet row, int index) throws SQLException {
        return new StoryboardTask(row.getString("id"), row.getString("book_id"), row.getString("owner_id"),
                row.getString("status"), row.getString("model"), row.getString("prompt_version"),
                row.getDouble("estimate"), (Double) row.getObject("budget"), row.getInt("total_calls"),
                row.getInt("done_calls"), row.getInt("input_tokens"), row.getInt("output_tokens"),
                row.getDouble("cost"), row.getString("source_sha"), row.getString("result_json"),
                row.getString("error"), row.getString("created_at"), row.getString("updated_at"));
    }

    public record EditRow(String baseTaskId, String resultJson, String editedAt) {
    }
}
