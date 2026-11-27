package com.cliff.knowledge;

import com.cliff.auth.AccountService;
import com.cliff.book.BookService;
import jakarta.validation.Valid;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;
import java.security.Principal;
import java.util.List;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/books/{bookId}/knowledge")
public class KnowledgeController {
    private final BookService books;
    private final AccountService accounts;
    private final KnowledgeService knowledge;

    public KnowledgeController(BookService books, AccountService accounts, KnowledgeService knowledge) {
        this.books = books;
        this.accounts = accounts;
        this.knowledge = knowledge;
    }

    @GetMapping("/characters")
    List<KnowledgeService.CharacterCard> characters(Principal principal, @PathVariable UUID bookId) {
        return knowledge.characters(ownedBook(principal, bookId));
    }

    @PostMapping("/characters")
    @ResponseStatus(HttpStatus.CREATED)
    KnowledgeService.CharacterCard createCharacter(Principal principal, @PathVariable UUID bookId,
                                                   @Valid @RequestBody CharacterInput input) {
        return knowledge.createCharacter(ownedBook(principal, bookId), input.name(), input.aliases(),
                input.identity());
    }

    @PatchMapping("/characters/{characterId}")
    KnowledgeService.CharacterCard updateCharacter(Principal principal, @PathVariable UUID bookId,
                                                   @PathVariable String characterId,
                                                   @Valid @RequestBody CharacterPatch input) {
        return knowledge.updateCharacter(ownedBook(principal, bookId), characterId, input.name(), input.aliases(),
                input.identity(), input.userConfirmed());
    }

    @PostMapping("/characters/{characterId}/merge")
    KnowledgeService.CharacterCard merge(Principal principal, @PathVariable UUID bookId,
                                         @PathVariable String characterId, @Valid @RequestBody MergeInput input) {
        return knowledge.merge(ownedBook(principal, bookId), characterId, input.targetId());
    }

    @DeleteMapping("/characters/{characterId}")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    void deleteCharacter(Principal principal, @PathVariable UUID bookId, @PathVariable String characterId) {
        knowledge.deleteCharacter(ownedBook(principal, bookId), characterId);
    }

    @GetMapping("/foreshadows")
    List<KnowledgeService.ForeshadowView> foreshadows(Principal principal, @PathVariable UUID bookId) {
        return knowledge.foreshadows(ownedBook(principal, bookId));
    }

    @PostMapping("/foreshadows")
    @ResponseStatus(HttpStatus.CREATED)
    KnowledgeService.ForeshadowView createForeshadow(Principal principal, @PathVariable UUID bookId,
                                                     @Valid @RequestBody ForeshadowInput input) {
        return knowledge.createForeshadow(ownedBook(principal, bookId), input.content(), input.chapterId(),
                input.quote(), input.strength());
    }

    @PostMapping("/foreshadows/{foreshadowId}/decide")
    KnowledgeService.ForeshadowView decide(Principal principal, @PathVariable UUID bookId,
                                           @PathVariable String foreshadowId, @Valid @RequestBody DecideInput input) {
        return knowledge.decide(ownedBook(principal, bookId), foreshadowId, input.decision());
    }

    @PatchMapping("/foreshadows/{foreshadowId}")
    KnowledgeService.ForeshadowView updateForeshadow(Principal principal, @PathVariable UUID bookId,
                                                     @PathVariable String foreshadowId,
                                                     @Valid @RequestBody ForeshadowPatch input) {
        return knowledge.updateForeshadow(ownedBook(principal, bookId), foreshadowId, input.content(),
                input.chapterId(), input.quote(), input.strength(), input.status());
    }

    @DeleteMapping("/foreshadows/{foreshadowId}")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    void deleteForeshadow(Principal principal, @PathVariable UUID bookId, @PathVariable String foreshadowId) {
        knowledge.deleteForeshadow(ownedBook(principal, bookId), foreshadowId);
    }

    private String ownedBook(Principal principal, UUID bookId) {
        return books.get(accounts.byUsername(principal.getName()).id(), bookId).id();
    }

    public record CharacterInput(@NotBlank @Size(max = 30) String name,
                                 @Size(max = 20) List<@Size(max = 30) String> aliases,
                                 @Size(max = 200) String identity) { }

    public record CharacterPatch(@Size(max = 30) String name,
                                 @Size(max = 20) List<@Size(max = 30) String> aliases,
                                 @Size(max = 200) String identity, Boolean userConfirmed) { }

    public record MergeInput(@NotBlank String targetId) { }

    public record ForeshadowInput(@NotBlank @Size(max = 200) String content, String chapterId,
                                  @Size(max = 50) String quote, @Min(1) @Max(5) Integer strength) { }

    public record DecideInput(@NotBlank @Pattern(regexp = "confirmed|rejected") String decision) { }

    public record ForeshadowPatch(@Size(max = 200) String content, String chapterId, @Size(max = 50) String quote,
                                  @Min(1) @Max(5) Integer strength,
                                  @Pattern(regexp = "suspected|confirmed|rejected") String status) { }
}