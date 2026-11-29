package com.cliff.storyboard.interfaces;

import com.cliff.auth.application.AccountService;
import com.cliff.book.application.BookService;
import com.cliff.book.domain.Book;
import com.cliff.storyboard.application.StoryboardService;
import com.cliff.storyboard.application.dto.Estimate;
import com.cliff.storyboard.application.dto.TaskView;
import com.cliff.storyboard.application.dto.View;
import com.cliff.storyboard.interfaces.dto.StartStoryboard;
import com.cliff.storyboard.interfaces.dto.StoryboardEdit;
import jakarta.validation.Valid;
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
@RequestMapping("/api/v1/books/{bookId}/storyboard")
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
    View view(Principal principal, @PathVariable UUID bookId) {
        return storyboard.view(ownedBook(principal, bookId).id());
    }

    @PostMapping("/estimate")
    Estimate estimate(Principal principal, @PathVariable UUID bookId) {
        String ownerId = accounts.byUsername(principal.getName()).id();
        return storyboard.estimate(ownerId, books.get(ownerId, bookId).id());
    }

    @PostMapping("/start")
    TaskView start(Principal principal, @PathVariable UUID bookId,
                   @RequestBody(required = false) StartStoryboard input) {
        String ownerId = accounts.byUsername(principal.getName()).id();
        return storyboard.start(ownerId, books.get(ownerId, bookId).id(), input == null ? null : input.budget());
    }

    @PostMapping("/{taskId}/cancel")
    TaskView cancel(Principal principal, @PathVariable UUID bookId, @PathVariable String taskId) {
        return storyboard.cancel(ownedBook(principal, bookId).id(), taskId);
    }

    @PutMapping("/edit")
    View edit(Principal principal, @PathVariable UUID bookId, @Valid @RequestBody StoryboardEdit input) {
        return storyboard.edit(ownedBook(principal, bookId).id(), input.lanes(), input.scenes());
    }

    @DeleteMapping("/edit")
    View deleteEdit(Principal principal, @PathVariable UUID bookId) {
        return storyboard.deleteEdit(ownedBook(principal, bookId).id());
    }

    private Book ownedBook(Principal principal, UUID bookId) {
        return books.get(accounts.byUsername(principal.getName()).id(), bookId);
    }
}
