package com.cliff.report.infrastructure;

import java.util.Optional;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Repository;

@Repository
public class ReportRepository {
    private final JdbcTemplate jdbc;

    public ReportRepository(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    public Optional<EditRow> find(String bookId) {
        return jdbc.query("SELECT result_json, edited_at FROM report_edits WHERE book_id = ?",
                (row, index) -> new EditRow(row.getString("result_json"), row.getString("edited_at")), bookId)
                .stream().findFirst();
    }

    public void upsert(String bookId, String resultJson, String editedAt) {
        jdbc.update("INSERT INTO report_edits(book_id, result_json, edited_at) VALUES (?, ?, ?) "
                        + "ON CONFLICT(book_id) DO UPDATE SET result_json = excluded.result_json, "
                        + "edited_at = excluded.edited_at",
                bookId, resultJson, editedAt);
    }

    public void delete(String bookId) {
        jdbc.update("DELETE FROM report_edits WHERE book_id = ?", bookId);
    }

    public record EditRow(String resultJson, String editedAt) {
    }
}
