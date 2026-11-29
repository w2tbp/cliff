package com.cliff.storyboard;

import com.cliff.auth.AccountService;
import com.cliff.book.BookService;
import jakarta.validation.Valid;
import jakarta.validation.constraints.DecimalMax;
import jakarta.validation.constraints.DecimalMin;
import java.security.Principal;
import java.util.UUID;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/books/{bookId}/storyboard")
public class StoryboardController {
    private final BookService books;
    private final AccountService accounts;
    private final StoryboardService storyboard;

    public StoryboardController(BookService books, AccountService accounts, StoryboardService storyboard) {
        this.books = books;
        this.accounts = accounts;
        this.storyboard = storyboard;
    }

    @GetMapping
    StoryboardService.View view(Principal principal, @PathVariable UUID bookId) {
        return storyboard.view(ownedBook(principal, bookId));
    }

    @PostMapping("/estimate")
    StoryboardService.Estimate estimate(Principal principal, @PathVariable UUID bookId) {
        String ownerId = accounts.byUsername(principal.getName()).id();
        return storyboard.estimate(ownerId, books.get(ownerId, bookId).id());
    }

    @PostMapping("/start")
    StoryboardService.TaskView start(Principal principal, @PathVariable UUID bookId,
                                     @RequestBody(required = false) StartInput input) {
        String ownerId = accounts.byUsername(principal.getName()).id();
        return storyboard.start(ownerId, books.get(ownerId, bookId).id(), input == null ? null : input.budget());
    }

    @PostMapping("/{taskId}/cancel")
    StoryboardService.TaskView cancel(Principal principal, @PathVariable UUID bookId, @PathVariable String taskId) {
        return storyboard.cancel(ownedBook(principal, bookId), taskId);
    }

    @PutMapping("/edit")
    StoryboardService.View edit(Principal principal, @PathVariable UUID bookId,
                                @Valid @RequestBody StoryboardService.EditInput input) {
        return storyboard.edit(ownedBook(principal, bookId), input.lanes(), input.scenes());
    }

    @DeleteMapping("/edit")
    StoryboardService.View deleteEdit(Principal principal, @PathVariable UUID bookId) {
        return storyboard.deleteEdit(ownedBook(principal, bookId));
    }

    private String ownedBook(Principal principal, UUID bookId) {
        return books.get(accounts.byUsername(principal.getName()).id(), bookId).id();
    }

    public record StartInput(
            @DecimalMin(value = "0.0", inclusive = false) @DecimalMax("10000.0") Double budget) { }
}
