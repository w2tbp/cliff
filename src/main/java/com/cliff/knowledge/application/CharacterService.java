package com.cliff.knowledge.application;

import com.cliff.analysis.application.AnalysisService;
import com.cliff.analysis.application.dto.ChapterView;
import com.cliff.common.api.ApiException;
import com.cliff.knowledge.application.dto.Appearance;
import com.cliff.knowledge.application.dto.CharacterCard;
import com.cliff.knowledge.domain.CharacterRecord;
import com.cliff.knowledge.infrastructure.KnowledgeRepository;
import com.cliff.manuscript.application.ChapterService;
import com.cliff.manuscript.domain.Chapter;
import com.fasterxml.jackson.databind.JsonNode;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.function.Function;
import java.util.stream.Collectors;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class CharacterService {
    private final KnowledgeRepository repository;
    private final AnalysisService analysis;
    private final ChapterService chapters;

    public CharacterService(KnowledgeRepository repository, AnalysisService analysis, ChapterService chapters) {
        this.repository = repository;
        this.analysis = analysis;
        this.chapters = chapters;
    }

    @Transactional
    public List<CharacterCard> characters(String bookId) {
        List<ChapterView> views = analysis.chapterViews(bookId);
        Map<String, Chapter> chapterMap = chapters.list(bookId).stream()
                .collect(Collectors.toMap(Chapter::id, Function.identity()));
        LinkedHashSet<String> known = new LinkedHashSet<>();
        for (CharacterRecord row : repository.characters(bookId)) {
            known.add(row.name());
            known.addAll(row.aliases());
        }
        String now = Instant.now().toString();
        for (JsonNode mention : mentions(views)) {
            String name = mention.path("name").asText("").trim();
            if (name.isEmpty() || known.contains(name)) continue;
            known.add(name);
            repository.insertCharacter(UUID.randomUUID().toString(), bookId, name, List.of(), "", false, "active",
                    now);
        }
        List<CharacterCard> cards = new ArrayList<>();
        for (CharacterRecord row : repository.characters(bookId)) {
            if (!row.status().equals("active")) continue;
            List<Appearance> appearances = new ArrayList<>();
            for (ChapterView view : views) {
                Chapter chapter = chapterMap.get(view.chapterId());
                for (JsonNode mention : mentionList(view.result())) {
                    String name = mention.path("name").asText("").trim();
                    if (!name.equals(row.name()) && !row.aliases().contains(name)) continue;
                    appearances.add(new Appearance(view.chapterId(), chapter == null ? 0 : chapter.position(),
                            chapter == null ? "" : chapter.title(), mention.path("note").asText(""),
                            mention.path("quote").asText(""), mention.get("evidence"),
                            mention.path("unsupported").asBoolean(false), view.stale()));
                }
            }
            appearances.sort(Comparator.comparingInt(Appearance::position));
            cards.add(new CharacterCard(row.id(), row.name(), row.aliases(), row.identity(), row.userConfirmed(),
                    appearances.isEmpty() ? null : appearances.get(0),
                    appearances.isEmpty() ? null : appearances.get(appearances.size() - 1),
                    appearances, appearances.stream().anyMatch(Appearance::stale), row.createdAt(), row.updatedAt()));
        }
        cards.sort(Comparator.comparing((CharacterCard card) ->
                        card.firstAppearance() == null ? Integer.MAX_VALUE : card.firstAppearance().position())
                .thenComparing(CharacterCard::name));
        return cards;
    }

    @Transactional
    public CharacterCard create(String bookId, String name, List<String> aliases, String identity) {
        String clean = name.trim();
        List<String> cleanAliases = cleanAliases(aliases, clean);
        String now = Instant.now().toString();
        CharacterRecord existing = repository.findCharacterByName(bookId, clean).orElse(null);
        if (existing != null) {
            if (existing.status().equals("active")) {
                throw new ApiException(HttpStatus.CONFLICT, "CHARACTER_EXISTS", "同名人物档案已存在");
            }
            repository.reactivateCharacter(existing.id(), cleanAliases, identity == null ? "" : identity, now);
            return card(bookId, existing.id());
        }
        String id = UUID.randomUUID().toString();
        repository.insertCharacter(id, bookId, clean, cleanAliases, identity == null ? "" : identity, true, "active",
                now);
        return card(bookId, id);
    }

    @Transactional
    public CharacterCard update(String bookId, String characterId, String name, List<String> aliases,
                                String identity, Boolean userConfirmed) {
        CharacterRecord row = require(bookId, characterId);
        String clean = name == null ? row.name() : name.trim();
        if (clean.isEmpty()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_CHARACTER", "人物姓名不能为空");
        }
        if (!clean.equals(row.name()) && repository.countCharactersNamed(bookId, clean, characterId) > 0) {
            throw new ApiException(HttpStatus.CONFLICT, "CHARACTER_EXISTS", "同名人物档案已存在");
        }
        List<String> cleanAliases = cleanAliases(aliases == null ? row.aliases() : aliases, clean);
        repository.updateCharacter(characterId, clean, cleanAliases,
                identity == null ? row.identity() : identity,
                userConfirmed == null ? row.userConfirmed() : userConfirmed,
                Instant.now().toString());
        return card(bookId, characterId);
    }

    @Transactional
    public CharacterCard merge(String bookId, String sourceId, String targetId) {
        CharacterRecord source = require(bookId, sourceId);
        CharacterRecord target = require(bookId, targetId);
        if (sourceId.equals(targetId)) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_MERGE", "不能合并到自身");
        }
        if (!source.status().equals("active") || !target.status().equals("active")) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_MERGE", "只能合并活跃档案");
        }
        LinkedHashSet<String> aliases = new LinkedHashSet<>(target.aliases());
        aliases.add(source.name());
        aliases.addAll(source.aliases());
        aliases.remove(target.name());
        String now = Instant.now().toString();
        repository.updateAliases(targetId, new ArrayList<>(aliases), now);
        repository.mergeInto(sourceId, targetId, now);
        return card(bookId, targetId);
    }

    @Transactional
    public void delete(String bookId, String characterId) {
        require(bookId, characterId);
        repository.updateCharacterStatus(characterId, "deleted", Instant.now().toString());
    }

    private CharacterCard card(String bookId, String id) {
        return characters(bookId).stream().filter(view -> view.id().equals(id)).findFirst()
                .orElseThrow(() -> new ApiException(HttpStatus.NOT_FOUND, "CHARACTER_NOT_FOUND", "人物档案不存在"));
    }

    private CharacterRecord require(String bookId, String id) {
        return repository.findCharacter(bookId, id)
                .orElseThrow(() -> new ApiException(HttpStatus.NOT_FOUND, "CHARACTER_NOT_FOUND", "人物档案不存在"));
    }

    private static List<String> cleanAliases(List<String> aliases, String name) {
        LinkedHashSet<String> clean = new LinkedHashSet<>();
        if (aliases != null) {
            for (String alias : aliases) {
                String trimmed = alias == null ? "" : alias.trim();
                if (!trimmed.isEmpty() && !trimmed.equals(name)) clean.add(trimmed);
            }
        }
        return new ArrayList<>(clean);
    }

    private static Iterable<JsonNode> mentions(List<ChapterView> views) {
        List<JsonNode> all = new ArrayList<>();
        for (ChapterView view : views) all.addAll(mentionList(view.result()));
        return all;
    }

    private static List<JsonNode> mentionList(JsonNode result) {
        List<JsonNode> list = new ArrayList<>();
        JsonNode characters = result.get("characters");
        if (characters != null && characters.isArray()) characters.forEach(list::add);
        return list;
    }
}
