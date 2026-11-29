package com.cliff.book.infrastructure;

import com.cliff.book.domain.Book;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.stereotype.Repository;

@Repository
public class BookRepository {
    private static final String SELECT = "SELECT b.id, b.title, b.author, b.created_at, "
            + "(SELECT COUNT(*) FROM sources s WHERE s.book_id = b.id) AS has_source, "
            + "(SELECT COUNT(*) FROM chapters c WHERE c.book_id = b.id) AS chapter_count FROM books b";
    private static final RowMapper<Book> MAPPER = (row, index) -> new Book(
            row.getString("id"), row.getString("title"), row.getString("author"), row.getString("created_at"),
            row.getInt("has_source") == 0 ? "empty" : row.getInt("chapter_count") == 0 ? "imported" : "ready");
    private final JdbcTemplate jdbc;

    public BookRepository(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    public List<Book> listByOwner(String ownerId) {
        return jdbc.query(SELECT + " WHERE b.owner_id = ? ORDER BY b.created_at DESC, b.id", MAPPER, ownerId);
    }

    public Optional<Book> findByOwner(String ownerId, UUID id) {
        return jdbc.query(SELECT + " WHERE b.id = ? AND b.owner_id = ?", MAPPER, id.toString(), ownerId)
                .stream().findFirst();
    }

    public boolean exists(UUID id) {
        return jdbc.queryForObject("SELECT COUNT(*) FROM books WHERE id = ?", Integer.class, id.toString()) > 0;
    }

    public void insert(String ownerId, Book book) {
        jdbc.update("INSERT INTO books(id, owner_id, title, author, created_at) VALUES (?, ?, ?, ?, ?)",
                book.id(), ownerId, book.title(), book.author(), book.createdAt());
    }

    public List<String> analysisCacheKeys(UUID id) {
        return jdbc.queryForList("SELECT cache_key FROM chapter_analyses WHERE book_id = ?",
                String.class, id.toString());
    }

    public void delete(UUID id, List<String> cacheKeys) {
        jdbc.update("DELETE FROM books WHERE id = ?", id.toString());
        for (String key : cacheKeys) {
            jdbc.update("DELETE FROM analysis_cache WHERE cache_key = ?", key);
        }
    }
}
