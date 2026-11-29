package com.cliff.manuscript.interfaces;

import com.cliff.auth.application.AccountService;
import com.cliff.book.application.BookService;
import com.cliff.manuscript.application.ChapterService;
import com.cliff.manuscript.application.dto.ChapterContent;
import com.cliff.manuscript.application.dto.SearchResult;
import com.cliff.manuscript.domain.Chapter;
import com.cliff.manuscript.interfaces.dto.ChapterIds;
import com.cliff.manuscript.interfaces.dto.RenameChapter;
import com.cliff.manuscript.interfaces.dto.SplitChapter;
import jakarta.validation.Valid;
import java.security.Principal;
import java.util.List;
import java.util.UUID;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/v1/books/{bookId}")
public class ChapterController {
    private final BookService books;
    private final AccountService accounts;
    private final ChapterService chapters;

    public ChapterController(BookService books, AccountService accounts, ChapterService chapters) {
        this.books = books;
        this.accounts = accounts;
        this.chapters = chapters;
    }

    @GetMapping("/chapters")
    List<Chapter> list(Principal principal, @PathVariable UUID bookId) {
        return chapters.list(ownedBook(principal, bookId));
    }

    @GetMapping("/chapters/{chapterId}/content")
    ChapterContent content(Principal principal, @PathVariable UUID bookId, @PathVariable String chapterId) {
        return chapters.content(ownedBook(principal, bookId), chapterId);
    }

    @PatchMapping("/chapters/{chapterId}")
    Chapter rename(Principal principal, @PathVariable UUID bookId, @PathVariable String chapterId,
                   @Valid @RequestBody RenameChapter input) {
        return chapters.rename(ownedBook(principal, bookId), chapterId, input.title());
    }

    @PostMapping("/chapters/merge")
    List<Chapter> merge(Principal principal, @PathVariable UUID bookId, @Valid @RequestBody ChapterIds input) {
        return chapters.merge(ownedBook(principal, bookId), input.ids());
    }

    @PostMapping("/chapters/{chapterId}/split")
    List<Chapter> split(Principal principal, @PathVariable UUID bookId, @PathVariable String chapterId,
                        @Valid @RequestBody SplitChapter input) {
        return chapters.splitAt(ownedBook(principal, bookId), chapterId, input.offset());
    }

    @DeleteMapping("/chapters/{chapterId}")
    List<Chapter> delete(Principal principal, @PathVariable UUID bookId, @PathVariable String chapterId) {
        return chapters.delete(ownedBook(principal, bookId), chapterId);
    }

    @PostMapping("/chapters/reorder")
    List<Chapter> reorder(Principal principal, @PathVariable UUID bookId, @Valid @RequestBody ChapterIds input) {
        return chapters.reorder(ownedBook(principal, bookId), input.ids());
    }

    @GetMapping("/search")
    SearchResult search(Principal principal, @PathVariable UUID bookId, @RequestParam("q") String query) {
        return chapters.search(ownedBook(principal, bookId), query);
    }

    private String ownedBook(Principal principal, UUID bookId) {
        return books.get(accounts.byUsername(principal.getName()).id(), bookId).id();
    }
}
