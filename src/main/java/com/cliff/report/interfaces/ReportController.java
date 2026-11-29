package com.cliff.report.interfaces;

import com.cliff.auth.application.AccountService;
import com.cliff.book.application.BookService;
import com.cliff.book.domain.Book;
import com.cliff.report.application.ReportService;
import com.cliff.report.application.dto.ReportView;
import com.fasterxml.jackson.databind.JsonNode;
import java.security.Principal;
import java.util.UUID;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/v1/books/{bookId}/report")
public class ReportController {
    private final BookService books;
    private final AccountService accounts;
    private final ReportService reports;

    public ReportController(BookService books, AccountService accounts, ReportService reports) {
        this.books = books;
        this.accounts = accounts;
        this.reports = reports;
    }

    @GetMapping
    ReportView report(Principal principal, @PathVariable UUID bookId) {
        return reports.report(ownedBook(principal, bookId));
    }

    @PutMapping("/edit")
    ReportView saveEdit(Principal principal, @PathVariable UUID bookId,
                        @RequestBody JsonNode patch) {
        return reports.saveEdit(ownedBook(principal, bookId), patch);
    }

    @DeleteMapping("/edit")
    ReportView deleteEdit(Principal principal, @PathVariable UUID bookId) {
        return reports.deleteEdit(ownedBook(principal, bookId));
    }

    private Book ownedBook(Principal principal, UUID bookId) {
        return books.get(accounts.byUsername(principal.getName()).id(), bookId);
    }
}
