package com.cliff.report.interfaces;

import com.cliff.auth.application.AccountService;
import com.cliff.book.application.BookService;
import com.cliff.book.domain.Book;
import com.cliff.report.application.ExportService;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.security.Principal;
import java.util.UUID;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/v1/books/{bookId}/export")
public class ExportController {
    private final BookService books;
    private final AccountService accounts;
    private final ExportService exports;
    private final ObjectMapper mapper;

    public ExportController(BookService books, AccountService accounts, ExportService exports, ObjectMapper mapper) {
        this.books = books;
        this.accounts = accounts;
        this.exports = exports;
        this.mapper = mapper;
    }

    @GetMapping("/report.md")
    ResponseEntity<String> markdown(Principal principal, @PathVariable UUID bookId,
                                    @RequestParam(defaultValue = "false") boolean quotes,
                                    @RequestParam(defaultValue = "false") boolean excerpts) {
        Book book = ownedBook(principal, bookId);
        return ResponseEntity.ok()
                .contentType(MediaType.parseMediaType("text/markdown;charset=UTF-8"))
                .header(HttpHeaders.CONTENT_DISPOSITION, attachment(book.title() + "-拆书报告.md"))
                .body(exports.markdown(book, quotes, excerpts));
    }

    @GetMapping("/data.json")
    ResponseEntity<String> json(Principal principal, @PathVariable UUID bookId,
                                @RequestParam(defaultValue = "false") boolean quotes,
                                @RequestParam(defaultValue = "false") boolean excerpts) throws Exception {
        Book book = ownedBook(principal, bookId);
        return ResponseEntity.ok()
                .contentType(MediaType.APPLICATION_JSON)
                .header(HttpHeaders.CONTENT_DISPOSITION, attachment(book.title() + "-拆书数据.json"))
                .body(mapper.writeValueAsString(exports.json(book, quotes, excerpts)));
    }

    private String attachment(String filename) {
        String encoded = URLEncoder.encode(filename, StandardCharsets.UTF_8).replace("+", "%20");
        return "attachment; filename=\"cliff-export\"; filename*=UTF-8''" + encoded;
    }

    private Book ownedBook(Principal principal, UUID bookId) {
        return books.get(accounts.byUsername(principal.getName()).id(), bookId);
    }
}
