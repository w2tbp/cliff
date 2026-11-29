package com.cliff.book.application;

import com.cliff.book.domain.Book;
import com.cliff.book.infrastructure.BookRepository;
import com.cliff.common.api.ApiException;
import com.cliff.infrastructure.storage.PrivateStorage;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Instant;
import java.util.Comparator;
import java.util.List;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;

@Service
public class BookService {
    private final BookRepository books;
    private final PrivateStorage storage;

    public BookService(BookRepository books, PrivateStorage storage) {
        this.books = books;
        this.storage = storage;
    }

    public List<Book> list(String ownerId) {
        return books.listByOwner(ownerId);
    }

    public Book create(String ownerId, String title, String author) {
        var book = new Book(UUID.randomUUID().toString(), title.strip(), author.strip(), Instant.now().toString(), "empty");
        books.insert(ownerId, book);
        return book;
    }

    public Book get(String ownerId, UUID id) {
        return books.findByOwner(ownerId, id).orElseThrow(() -> {
            if (books.exists(id)) {
                return new ApiException(HttpStatus.FORBIDDEN, "FORBIDDEN", "无权访问这本书");
            }
            return new ApiException(HttpStatus.NOT_FOUND, "NOT_FOUND", "书籍不存在");
        });
    }

    public void delete(String ownerId, UUID id) {
        get(ownerId, id);
        books.delete(id, books.analysisCacheKeys(id));
        Path directory = storage.originalsDirectory().resolve("texts").resolve(id.toString());
        if (!Files.exists(directory)) return;
        try (var paths = Files.walk(directory)) {
            for (Path path : paths.sorted(Comparator.reverseOrder()).toList()) Files.delete(path);
        } catch (IOException exception) {
            throw new ApiException(HttpStatus.INTERNAL_SERVER_ERROR, "BOOK_DELETE_FAILED", "书籍文件清理失败");
        }
    }
}
