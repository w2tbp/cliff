package com.cliff.book;

import com.cliff.auth.AccountService;
import jakarta.validation.Valid;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Size;
import java.security.Principal;
import java.util.List;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/books")
public class BookController {
    private final BookService books;
    private final AccountService accounts;

    public BookController(BookService books, AccountService accounts) {
        this.books = books;
        this.accounts = accounts;
    }

    @GetMapping
    List<BookService.Book> list(Principal principal) {
        return books.list(accounts.byUsername(principal.getName()).id());
    }

    @PostMapping
    @ResponseStatus(HttpStatus.CREATED)
    BookService.Book create(Principal principal, @Valid @RequestBody CreateBook input) {
        return books.create(accounts.byUsername(principal.getName()).id(), input.title(), input.author());
    }

    @GetMapping("/{id}")
    BookService.Book get(Principal principal, @PathVariable UUID id) {
        return books.get(accounts.byUsername(principal.getName()).id(), id);
    }

    @DeleteMapping("/{id}")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    void delete(Principal principal, @PathVariable UUID id) {
        books.delete(accounts.byUsername(principal.getName()).id(), id);
    }

    public record CreateBook(@NotBlank @Size(max = 120) String title,
                             @NotNull @Size(max = 80) String author) { }
}
