package com.cliff.manuscript.infrastructure;

import java.sql.ResultSet;
import java.sql.SQLException;
import java.util.Optional;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Repository;

@Repository
public class SourceRepository {
    private final JdbcTemplate jdbc;

    public SourceRepository(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    public Optional<SourceRow> findByBook(String bookId) {
        return jdbc.query("SELECT * FROM sources WHERE book_id = ?", SourceRepository::map, bookId)
                .stream().findFirst();
    }

    public boolean existsByBook(String bookId) {
        return jdbc.queryForObject("SELECT COUNT(*) FROM sources WHERE book_id = ?", Integer.class, bookId) > 0;
    }

    public void insert(SourceRow row) {
        jdbc.update("INSERT INTO sources(id, book_id, filename, encoding, byte_size, char_count, created_at) "
                        + "VALUES (?, ?, ?, ?, ?, ?, ?)",
                row.id(), row.bookId(), row.filename(), row.encoding(), row.byteSize(), row.charCount(),
                row.createdAt());
    }

    public void deleteByBook(String bookId) {
        jdbc.update("DELETE FROM sources WHERE book_id = ?", bookId);
    }

    public void markCleaned(String bookId) {
        jdbc.update("UPDATE sources SET cleaned = 1, split_at = NULL WHERE book_id = ?", bookId);
        jdbc.update("DELETE FROM chapters WHERE book_id = ?", bookId);
    }

    public void markSplit(String bookId, String at) {
        jdbc.update("UPDATE sources SET split_at = ? WHERE book_id = ?", at, bookId);
    }

    public void updateCharCount(String bookId, int charCount) {
        jdbc.update("UPDATE sources SET char_count = ? WHERE book_id = ?", charCount, bookId);
    }

    private static SourceRow map(ResultSet row, int index) throws SQLException {
        return new SourceRow(row.getString("id"), row.getString("book_id"), row.getString("filename"),
                row.getString("encoding"), row.getLong("byte_size"), row.getInt("char_count"),
                row.getInt("cleaned") == 1, row.getString("split_at") != null, row.getString("created_at"));
    }

    public record SourceRow(String id, String bookId, String filename, String encoding, long byteSize,
                            int charCount, boolean cleaned, boolean split, String createdAt) {
    }
}
