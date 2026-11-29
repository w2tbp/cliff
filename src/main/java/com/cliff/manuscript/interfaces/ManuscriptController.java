package com.cliff.manuscript.interfaces;

import com.cliff.auth.application.AccountService;
import com.cliff.book.application.BookService;
import com.cliff.common.api.ApiException;
import com.cliff.manuscript.application.CleaningService;
import com.cliff.manuscript.application.ChapterService;
import com.cliff.manuscript.application.ImportService;
import com.cliff.manuscript.application.SplitService;
import com.cliff.manuscript.application.SplitSuggestionService;
import com.cliff.manuscript.application.dto.SourceView;
import com.cliff.manuscript.application.dto.SplitSuggestionView;
import com.cliff.manuscript.domain.Chapter;
import com.cliff.manuscript.interfaces.dto.ApplyCleaning;
import com.cliff.manuscript.interfaces.dto.ApplySplit;
import java.io.IOException;
import java.security.Principal;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.multipart.MultipartFile;

@RestController
@RequestMapping("/api/v1/books/{bookId}")
public class ManuscriptController {
    private final BookService books;
    private final AccountService accounts;
    private final ImportService imports;
    private final CleaningService cleaning;
    private final SplitService splitter;
    private final ChapterService chapters;
    private final SplitSuggestionService suggestions;

    public ManuscriptController(BookService books, AccountService accounts, ImportService imports,
                                CleaningService cleaning, SplitService splitter, ChapterService chapters,
                                SplitSuggestionService suggestions) {
        this.books = books;
        this.accounts = accounts;
        this.imports = imports;
        this.cleaning = cleaning;
        this.splitter = splitter;
        this.chapters = chapters;
        this.suggestions = suggestions;
    }

    @PostMapping("/import")
    SourceView importFile(Principal principal, @PathVariable UUID bookId,
                          @RequestParam("file") MultipartFile file,
                          @RequestParam(value = "encoding", required = false) String encoding,
                          @RequestParam(value = "replace", defaultValue = "false") boolean replace) {
        String id = ownedBook(principal, bookId);
        byte[] bytes;
        try {
            bytes = file.getBytes();
        } catch (IOException exception) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "UPLOAD_FAILED", "文件读取失败，请重试");
        }
        return imports.importFile(id, file.getOriginalFilename(), bytes, encoding, replace);
    }

    @GetMapping("/source")
    SourceView source(Principal principal, @PathVariable UUID bookId) {
        return imports.source(ownedBook(principal, bookId));
    }

    @GetMapping("/cleaning/preview")
    Map<String, Object> cleaningPreview(Principal principal, @PathVariable UUID bookId) {
        String id = ownedBook(principal, bookId);
        var rules = cleaning.rules().stream()
                .map(rule -> Map.of("id", rule.id(), "description", rule.description())).toList();
        return Map.of("rules", rules, "matches", cleaning.preview(id));
    }

    @PostMapping("/cleaning/apply")
    Map<String, Object> cleaningApply(Principal principal, @PathVariable UUID bookId,
                                      @RequestBody(required = false) ApplyCleaning input) {
        String id = ownedBook(principal, bookId);
        int removed = cleaning.apply(id, input == null ? null : input.lines());
        return Map.of("removed", removed, "source", imports.source(id));
    }

    @PostMapping("/split")
    Map<String, Object> split(Principal principal, @PathVariable UUID bookId) {
        String id = ownedBook(principal, bookId);
        int count = splitter.split(id);
        return Map.of("count", count, "chapters", chapters.list(id));
    }

    @PostMapping("/split/suggest")
    SplitSuggestionView suggestSplit(Principal principal, @PathVariable UUID bookId) {
        String ownerId = accounts.byUsername(principal.getName()).id();
        return suggestions.suggest(ownerId, books.get(ownerId, bookId).id());
    }

    @PostMapping("/split/apply")
    List<Chapter> applySplit(Principal principal, @PathVariable UUID bookId, @RequestBody ApplySplit input) {
        return suggestions.apply(ownedBook(principal, bookId), input.boundaries());
    }

    private String ownedBook(Principal principal, UUID bookId) {
        return books.get(accounts.byUsername(principal.getName()).id(), bookId).id();
    }
}
