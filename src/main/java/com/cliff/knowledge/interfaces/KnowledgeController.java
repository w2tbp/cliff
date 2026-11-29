package com.cliff.knowledge.interfaces;

import com.cliff.auth.application.AccountService;
import com.cliff.book.application.BookService;
import com.cliff.knowledge.application.CharacterService;
import com.cliff.knowledge.application.ForeshadowService;
import com.cliff.knowledge.application.dto.CharacterCard;
import com.cliff.knowledge.application.dto.ForeshadowView;
import com.cliff.knowledge.interfaces.dto.CharacterInput;
import com.cliff.knowledge.interfaces.dto.CharacterPatch;
import com.cliff.knowledge.interfaces.dto.DecideForeshadow;
import com.cliff.knowledge.interfaces.dto.ForeshadowInput;
import com.cliff.knowledge.interfaces.dto.ForeshadowPatch;
import com.cliff.knowledge.interfaces.dto.MergeCharacter;
import jakarta.validation.Valid;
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
@RequestMapping("/api/v1/books/{bookId}/knowledge")
public class KnowledgeController {
    private final BookService books;
    private final AccountService accounts;
    private final CharacterService characters;
    private final ForeshadowService foreshadows;

    public KnowledgeController(BookService books, AccountService accounts, CharacterService characters,
                               ForeshadowService foreshadows) {
        this.books = books;
        this.accounts = accounts;
        this.characters = characters;
        this.foreshadows = foreshadows;
    }

    @GetMapping("/characters")
    List<CharacterCard> characters(Principal principal, @PathVariable UUID bookId) {
        return characters.characters(ownedBook(principal, bookId));
    }

    @PostMapping("/characters")
    @ResponseStatus(HttpStatus.CREATED)
    CharacterCard createCharacter(Principal principal, @PathVariable UUID bookId,
                                  @Valid @RequestBody CharacterInput input) {
        return characters.create(ownedBook(principal, bookId), input.name(), input.aliases(), input.identity());
    }

    @PatchMapping("/characters/{characterId}")
    CharacterCard updateCharacter(Principal principal, @PathVariable UUID bookId, @PathVariable String characterId,
                                  @Valid @RequestBody CharacterPatch input) {
        return characters.update(ownedBook(principal, bookId), characterId, input.name(), input.aliases(),
                input.identity(), input.userConfirmed());
    }

    @PostMapping("/characters/{characterId}/merge")
    CharacterCard merge(Principal principal, @PathVariable UUID bookId, @PathVariable String characterId,
                        @Valid @RequestBody MergeCharacter input) {
        return characters.merge(ownedBook(principal, bookId), characterId, input.targetId());
    }

    @DeleteMapping("/characters/{characterId}")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    void deleteCharacter(Principal principal, @PathVariable UUID bookId, @PathVariable String characterId) {
        characters.delete(ownedBook(principal, bookId), characterId);
    }

    @GetMapping("/foreshadows")
    List<ForeshadowView> foreshadows(Principal principal, @PathVariable UUID bookId) {
        return foreshadows.foreshadows(ownedBook(principal, bookId));
    }

    @PostMapping("/foreshadows")
    @ResponseStatus(HttpStatus.CREATED)
    ForeshadowView createForeshadow(Principal principal, @PathVariable UUID bookId,
                                    @Valid @RequestBody ForeshadowInput input) {
        return foreshadows.create(ownedBook(principal, bookId), input.content(), input.chapterId(), input.quote(),
                input.strength());
    }

    @PostMapping("/foreshadows/{foreshadowId}/decide")
    ForeshadowView decide(Principal principal, @PathVariable UUID bookId, @PathVariable String foreshadowId,
                          @Valid @RequestBody DecideForeshadow input) {
        return foreshadows.decide(ownedBook(principal, bookId), foreshadowId, input.decision());
    }

    @PatchMapping("/foreshadows/{foreshadowId}")
    ForeshadowView updateForeshadow(Principal principal, @PathVariable UUID bookId, @PathVariable String foreshadowId,
                                    @Valid @RequestBody ForeshadowPatch input) {
        return foreshadows.update(ownedBook(principal, bookId), foreshadowId, input.content(), input.chapterId(),
                input.quote(), input.strength(), input.status());
    }

    @DeleteMapping("/foreshadows/{foreshadowId}")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    void deleteForeshadow(Principal principal, @PathVariable UUID bookId, @PathVariable String foreshadowId) {
        foreshadows.delete(ownedBook(principal, bookId), foreshadowId);
    }

    private String ownedBook(Principal principal, UUID bookId) {
        return books.get(accounts.byUsername(principal.getName()).id(), bookId).id();
    }
}
