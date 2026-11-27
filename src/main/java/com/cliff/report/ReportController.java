package com.cliff.report;

import com.cliff.auth.AccountService;
import com.cliff.book.BookService;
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
@RequestMapping("/api/books/{bookId}/report")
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
    ReportService.ReportView report(Principal principal, @PathVariable UUID bookId) {
        return reports.report(ownedBook(principal, bookId));
    }

    @PutMapping("/edit")
    ReportService.ReportView saveEdit(Principal principal, @PathVariable UUID bookId,
                                      @RequestBody JsonNode patch) {
        return reports.saveEdit(ownedBook(principal, bookId), patch);
    }

    @DeleteMapping("/edit")
    ReportService.ReportView deleteEdit(Principal principal, @PathVariable UUID bookId) {
        return reports.deleteEdit(ownedBook(principal, bookId));
    }

    private BookService.Book ownedBook(Principal principal, UUID bookId) {
        return books.get(accounts.byUsername(principal.getName()).id(), bookId);
    }
}