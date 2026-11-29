package com.cliff.analysis.interfaces;

import com.cliff.analysis.application.AnalysisService;
import com.cliff.analysis.application.dto.AnalysisEstimate;
import com.cliff.analysis.application.dto.AnalysisOverview;
import com.cliff.analysis.application.dto.AnalysisTaskView;
import com.cliff.analysis.application.dto.ChapterView;
import com.cliff.analysis.interfaces.dto.EditAnalysis;
import com.cliff.analysis.interfaces.dto.StartAnalysis;
import com.cliff.auth.application.AccountService;
import com.cliff.book.application.BookService;
import jakarta.validation.Valid;
import java.security.Principal;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/v1/books/{bookId}/analysis")
public class AnalysisController {
    private final BookService books;
    private final AccountService accounts;
    private final AnalysisService analysis;

    public AnalysisController(BookService books, AccountService accounts, AnalysisService analysis) {
        this.books = books;
        this.accounts = accounts;
        this.analysis = analysis;
    }

    @GetMapping
    AnalysisOverview latest(Principal principal, @PathVariable UUID bookId) {
        return analysis.latest(ownedBook(principal, bookId));
    }

    @PostMapping("/estimate")
    AnalysisEstimate estimate(Principal principal, @PathVariable UUID bookId) {
        return analysis.estimate(ownedBook(principal, bookId));
    }

    @PostMapping("/start")
    AnalysisTaskView start(Principal principal, @PathVariable UUID bookId,
                           @RequestBody(required = false) StartAnalysis input) {
        String ownerId = accounts.byUsername(principal.getName()).id();
        String id = books.get(ownerId, bookId).id();
        return analysis.start(ownerId, id, input == null ? null : input.budget());
    }

    @PostMapping("/{taskId}/cancel")
    AnalysisTaskView cancel(Principal principal, @PathVariable UUID bookId, @PathVariable String taskId) {
        return analysis.cancel(ownedBook(principal, bookId), taskId);
    }

    @PostMapping("/{taskId}/retry")
    AnalysisTaskView retry(Principal principal, @PathVariable UUID bookId, @PathVariable String taskId) {
        return analysis.retry(ownedBook(principal, bookId), taskId);
    }

    @GetMapping("/chapters/{chapterId}")
    ChapterView chapterView(Principal principal, @PathVariable UUID bookId, @PathVariable String chapterId) {
        return analysis.chapterView(ownedBook(principal, bookId), chapterId);
    }

    @PutMapping("/chapters/{chapterId}/edit")
    ChapterView saveEdit(Principal principal, @PathVariable UUID bookId, @PathVariable String chapterId,
                         @Valid @RequestBody EditAnalysis input) {
        return analysis.saveEdit(ownedBook(principal, bookId), chapterId, input.result());
    }

    @DeleteMapping("/chapters/{chapterId}/edit")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    void deleteEdit(Principal principal, @PathVariable UUID bookId, @PathVariable String chapterId) {
        analysis.deleteEdit(ownedBook(principal, bookId), chapterId);
    }

    private String ownedBook(Principal principal, UUID bookId) {
        return books.get(accounts.byUsername(principal.getName()).id(), bookId).id();
    }
}
