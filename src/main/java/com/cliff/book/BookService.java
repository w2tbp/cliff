package com.cliff.book;

import com.cliff.storage.PrivateStorage;
import com.cliff.web.ApiException;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Instant;
import java.util.Comparator;
import java.util.List;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.stereotype.Service;

@Service
public class BookService {
    private static final String SELECT = "SELECT b.id, b.title, b.author, b.created_at, "
            + "(SELECT COUNT(*) FROM sources s WHERE s.book_id = b.id) AS has_source, "
            + "(SELECT COUNT(*) FROM chapters c WHERE c.book_id = b.id) AS chapter_count FROM books b";
    private static final RowMapper<Book> MAPPER = (row, index) -> new Book(
            row.getString("id"), row.getString("title"), row.getString("author"), row.getString("created_at"),
            row.getInt("has_source") == 0 ? "empty" : row.getInt("chapter_count") == 0 ? "imported" : "ready");
    private final JdbcTemplate jdbc;
    private final PrivateStorage storage;

    public BookService(JdbcTemplate jdbc, PrivateStorage storage) {
        this.jdbc = jdbc;
        this.storage = storage;
    }

    public List<Book> list(String ownerId) {
        return jdbc.query(SELECT + " WHERE b.owner_id = ? ORDER BY b.created_at DESC, b.id", MAPPER, ownerId);
    }

    public Book create(String ownerId, String title, String author) {
        var book = new Book(UUID.randomUUID().toString(), title.strip(), author.strip(), Instant.now().toString(), "empty");
        jdbc.update("INSERT INTO books(id, owner_id, title, author, created_at) VALUES (?, ?, ?, ?, ?)",
                book.id(), ownerId, book.title(), book.author(), book.createdAt());
        return book;
    }

    public Book get(String ownerId, UUID id) {
        var books = jdbc.query(SELECT + " WHERE b.id = ? AND b.owner_id = ?", MAPPER, id.toString(), ownerId);
        if (!books.isEmpty()) return books.get(0);
        if (jdbc.queryForObject("SELECT COUNT(*) FROM books WHERE id = ?", Integer.class, id.toString()) > 0) {
            throw new ApiException(HttpStatus.FORBIDDEN, "FORBIDDEN", "无权访问这本书");
        }
        throw new ApiException(HttpStatus.NOT_FOUND, "NOT_FOUND", "书籍不存在");
    }

    public void delete(String ownerId, UUID id) {
        get(ownerId, id);
        List<String> cacheKeys = jdbc.queryForList("SELECT cache_key FROM chapter_analyses WHERE book_id = ?",
                String.class, id.toString());
        jdbc.update("DELETE FROM books WHERE id = ?", id.toString());
        for (String key : cacheKeys) {
            jdbc.update("DELETE FROM analysis_cache WHERE cache_key = ?", key);
        }
        Path directory = storage.originalsDirectory().resolve("texts").resolve(id.toString());
        if (!Files.exists(directory)) return;
        try (var paths = Files.walk(directory)) {
            for (Path path : paths.sorted(Comparator.reverseOrder()).toList()) Files.delete(path);
        } catch (IOException exception) {
            throw new ApiException(HttpStatus.INTERNAL_SERVER_ERROR, "BOOK_DELETE_FAILED", "书籍文件清理失败");
        }
    }

    public record Book(String id, String title, String author, String createdAt, String status) { }
}
