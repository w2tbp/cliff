package com.cliff.analysis;

import com.cliff.auth.AccountService;
import com.cliff.book.BookService;
import com.fasterxml.jackson.databind.JsonNode;
import jakarta.validation.Valid;
import jakarta.validation.constraints.DecimalMax;
import jakarta.validation.constraints.DecimalMin;
import jakarta.validation.constraints.NotNull;
import java.security.Principal;
import java.util.List;
import java.util.Map;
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
@RequestMapping("/api/books/{bookId}/analysis")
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
    Map<String, Object> latest(Principal principal, @PathVariable UUID bookId) {
        String id = ownedBook(principal, bookId);
        AnalysisService.TaskView task = analysis.latest(id);
        List<AnalysisService.ChapterRow> rows = task == null ? List.of() : analysis.chapterRows(id, task.id());
        return Map.of("task", task == null ? Map.of() : task, "chapters", rows);
    }

    @PostMapping("/estimate")
    AnalysisService.Estimate estimate(Principal principal, @PathVariable UUID bookId) {
        return analysis.estimate(ownedBook(principal, bookId));
    }

    @PostMapping("/start")
    AnalysisService.TaskView start(Principal principal, @PathVariable UUID bookId,
                                   @RequestBody(required = false) StartInput input) {
        String ownerId = accounts.byUsername(principal.getName()).id();
        String id = books.get(ownerId, bookId).id();
        return analysis.start(ownerId, id, input == null ? null : input.budget());
    }

    @PostMapping("/{taskId}/cancel")
    AnalysisService.TaskView cancel(Principal principal, @PathVariable UUID bookId, @PathVariable String taskId) {
        return analysis.cancel(ownedBook(principal, bookId), taskId);
    }

    @PostMapping("/{taskId}/retry")
    AnalysisService.TaskView retry(Principal principal, @PathVariable UUID bookId, @PathVariable String taskId) {
        return analysis.retry(ownedBook(principal, bookId), taskId);
    }

    @GetMapping("/chapters/{chapterId}")
    AnalysisService.ChapterView chapterView(Principal principal, @PathVariable UUID bookId,
                                            @PathVariable String chapterId) {
        return analysis.chapterView(ownedBook(principal, bookId), chapterId);
    }

    @PutMapping("/chapters/{chapterId}/edit")
    AnalysisService.ChapterView saveEdit(Principal principal, @PathVariable UUID bookId,
                                         @PathVariable String chapterId, @Valid @RequestBody EditInput input) {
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

    public record StartInput(
            @DecimalMin(value = "0.0", inclusive = false) @DecimalMax("10000.0") Double budget) { }

    public record EditInput(@NotNull JsonNode result) { }
}