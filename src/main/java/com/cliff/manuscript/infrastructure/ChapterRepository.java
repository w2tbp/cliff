package com.cliff.manuscript.infrastructure;

import com.cliff.manuscript.domain.Chapter;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Repository;

@Repository
public class ChapterRepository {
    private final JdbcTemplate jdbc;

    public ChapterRepository(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    public List<Chapter> list(String bookId) {
        return jdbc.query("SELECT * FROM chapters WHERE book_id = ? ORDER BY position", ChapterRepository::map, bookId);
    }

    public Optional<Chapter> find(String bookId, String chapterId) {
        return jdbc.query("SELECT * FROM chapters WHERE id = ? AND book_id = ?", ChapterRepository::map,
                chapterId, bookId).stream().findFirst();
    }

    public void deleteAll(String bookId) {
        jdbc.update("DELETE FROM chapters WHERE book_id = ?", bookId);
    }

    public void insert(String bookId, int position, String title, int start, int end, int charCount,
                       String confidence, String abnormal, String now) {
        jdbc.update("INSERT INTO chapters(id, book_id, position, title, start_offset, end_offset, "
                        + "char_count, confidence, abnormal, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
                UUID.randomUUID().toString(), bookId, position, title, start, end, charCount, confidence,
                abnormal, now);
    }

    public void updateTitle(String id, String title, String now) {
        jdbc.update("UPDATE chapters SET title = ?, confidence = 'manual', updated_at = ? WHERE id = ?",
                title, now, id);
    }

    public void updateRange(String id, int start, int end, int charCount, String abnormal, String now) {
        jdbc.update("UPDATE chapters SET start_offset = ?, end_offset = ?, char_count = ?, confidence = 'manual', "
                        + "abnormal = ?, updated_at = ? WHERE id = ?",
                start, end, charCount, abnormal, now, id);
    }

    public void updateEnd(String id, int end, int charCount, String abnormal, String now) {
        jdbc.update("UPDATE chapters SET end_offset = ?, char_count = ?, confidence = 'manual', abnormal = ?, "
                + "updated_at = ? WHERE id = ?", end, charCount, abnormal, now, id);
    }

    public void updateOffsets(String id, int start, int end, String now) {
        jdbc.update("UPDATE chapters SET start_offset = ?, end_offset = ?, updated_at = ? WHERE id = ?",
                start, end, now, id);
    }

    public void updatePosition(String id, int position, String now) {
        jdbc.update("UPDATE chapters SET position = ?, updated_at = ? WHERE id = ?", position, now, id);
    }

    public void updatePositionOnly(String id, int position) {
        jdbc.update("UPDATE chapters SET position = ? WHERE id = ?", position, id);
    }

    public void delete(String id) {
        jdbc.update("DELETE FROM chapters WHERE id = ?", id);
    }

    public void shiftOffsets(String bookId, int delta, int fromOffset) {
        jdbc.update("UPDATE chapters SET start_offset = start_offset - ?, end_offset = end_offset - ? "
                + "WHERE book_id = ? AND start_offset >= ?", delta, delta, bookId, fromOffset);
    }

    private static Chapter map(ResultSet row, int index) throws SQLException {
        return new Chapter(row.getString("id"), row.getString("title"), row.getInt("position"),
                row.getInt("start_offset"), row.getInt("end_offset"), row.getInt("char_count"),
                row.getString("confidence"), row.getString("abnormal"), row.getString("updated_at"));
    }
}
