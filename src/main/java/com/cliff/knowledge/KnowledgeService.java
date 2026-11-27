package com.cliff.knowledge;

import com.cliff.analysis.AnalysisService;
import com.cliff.manuscript.ChapterService;
import com.cliff.web.ApiException;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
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
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class KnowledgeService {
    private final JdbcTemplate jdbc;
    private final AnalysisService analysis;
    private final ChapterService chapters;
    private final ObjectMapper mapper = new ObjectMapper();

    public KnowledgeService(JdbcTemplate jdbc, AnalysisService analysis, ChapterService chapters) {
        this.jdbc = jdbc;
        this.analysis = analysis;
        this.chapters = chapters;
    }

    @Transactional
    public List<CharacterCard> characters(String bookId) {
        List<AnalysisService.ChapterView> views = analysis.chapterViews(bookId);
        Map<String, ChapterService.Chapter> chapterMap = chapterMap(bookId);
        List<CharacterRow> rows = characterRows(bookId);
        LinkedHashSet<String> known = new LinkedHashSet<>();
        for (CharacterRow row : rows) {
            known.add(row.name());
            known.addAll(row.aliases());
        }
        String now = Instant.now().toString();
        for (JsonNode mention : mentions(views)) {
            String name = mention.path("name").asText("").trim();
            if (name.isEmpty() || known.contains(name)) continue;
            known.add(name);
            jdbc.update("INSERT INTO knowledge_characters(id, book_id, name, aliases, identity, user_confirmed, "
                            + "status, created_at, updated_at) VALUES (?, ?, ?, '[]', '', 0, 'active', ?, ?)",
                    UUID.randomUUID().toString(), bookId, name, now, now);
        }
        List<CharacterCard> cards = new ArrayList<>();
        for (CharacterRow row : characterRows(bookId)) {
            if (!row.status().equals("active")) continue;
            List<Appearance> appearances = new ArrayList<>();
            for (AnalysisService.ChapterView view : views) {
                ChapterService.Chapter chapter = chapterMap.get(view.chapterId());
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
    public CharacterCard createCharacter(String bookId, String name, List<String> aliases, String identity) {
        String clean = name.trim();
        List<String> cleanAliases = cleanAliases(aliases, clean);
        String now = Instant.now().toString();
        var existing = jdbc.query("SELECT id, status FROM knowledge_characters WHERE book_id = ? AND name = ?",
                (row, index) -> new String[] {row.getString("id"), row.getString("status")}, bookId, clean);
        if (!existing.isEmpty()) {
            if (existing.get(0)[1].equals("active")) {
                throw new ApiException(HttpStatus.CONFLICT, "CHARACTER_EXISTS", "同名人物档案已存在");
            }
            jdbc.update("UPDATE knowledge_characters SET status = 'active', merged_into = NULL, aliases = ?, "
                            + "identity = ?, user_confirmed = 1, updated_at = ? WHERE id = ?",
                    writeJson(cleanAliases), identity == null ? "" : identity, now, existing.get(0)[0]);
            return card(bookId, existing.get(0)[0]);
        }
        String id = UUID.randomUUID().toString();
        jdbc.update("INSERT INTO knowledge_characters(id, book_id, name, aliases, identity, user_confirmed, "
                        + "status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, 1, 'active', ?, ?)",
                id, bookId, clean, writeJson(cleanAliases), identity == null ? "" : identity, now, now);
        return card(bookId, id);
    }

    @Transactional
    public CharacterCard updateCharacter(String bookId, String characterId, String name, List<String> aliases,
                                         String identity, Boolean userConfirmed) {
        CharacterRow row = requireCharacter(bookId, characterId);
        String clean = name == null ? row.name() : name.trim();
        if (clean.isEmpty()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_CHARACTER", "人物姓名不能为空");
        }
        if (!clean.equals(row.name())) {
            Integer clash = jdbc.queryForObject("SELECT COUNT(*) FROM knowledge_characters "
                    + "WHERE book_id = ? AND name = ? AND id <> ?", Integer.class, bookId, clean, characterId);
            if (clash != null && clash > 0) {
                throw new ApiException(HttpStatus.CONFLICT, "CHARACTER_EXISTS", "同名人物档案已存在");
            }
        }
        List<String> cleanAliases = cleanAliases(aliases == null ? row.aliases() : aliases, clean);
        jdbc.update("UPDATE knowledge_characters SET name = ?, aliases = ?, identity = ?, user_confirmed = ?, "
                        + "updated_at = ? WHERE id = ?",
                clean, writeJson(cleanAliases), identity == null ? row.identity() : identity,
                userConfirmed == null ? (row.userConfirmed() ? 1 : 0) : (userConfirmed ? 1 : 0),
                Instant.now().toString(), characterId);
        return card(bookId, characterId);
    }

    @Transactional
    public CharacterCard merge(String bookId, String sourceId, String targetId) {
        CharacterRow source = requireCharacter(bookId, sourceId);
        CharacterRow target = requireCharacter(bookId, targetId);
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
        jdbc.update("UPDATE knowledge_characters SET aliases = ?, updated_at = ? WHERE id = ?",
                writeJson(new ArrayList<>(aliases)), now, targetId);
        jdbc.update("UPDATE knowledge_characters SET status = 'merged', merged_into = ?, updated_at = ? WHERE id = ?",
                targetId, now, sourceId);
        return card(bookId, targetId);
    }

    @Transactional
    public void deleteCharacter(String bookId, String characterId) {
        requireCharacter(bookId, characterId);
        jdbc.update("UPDATE knowledge_characters SET status = 'deleted', updated_at = ? WHERE id = ?",
                Instant.now().toString(), characterId);
    }

    @Transactional
    public List<ForeshadowView> foreshadows(String bookId) {
        List<AnalysisService.ChapterView> views = analysis.chapterViews(bookId);
        Map<String, ChapterService.Chapter> chapterMap = chapterMap(bookId);
        List<ForeshadowRow> modelRows = jdbc.query("SELECT * FROM knowledge_foreshadows "
                        + "WHERE book_id = ? AND origin = 'model'", KnowledgeService::mapForeshadow, bookId);
        String now = Instant.now().toString();
        for (AnalysisService.ChapterView view : views) {
            JsonNode hook = view.result().get("hook");
            if (hook == null || hook.isNull()) continue;
            String content = hook.path("content").asText("");
            if (content.isEmpty()) continue;
            String quote = hook.path("quote").asText("");
            int strength = hook.path("strength").asInt(3);
            var match = modelRows.stream().filter(row -> row.chapterId() != null
                    && row.chapterId().equals(view.chapterId()) && row.content().equals(content)).findFirst();
            if (match.isPresent()) {
                ForeshadowRow row = match.get();
                if (!view.stale() && !row.baseContentSha().equals(view.contentSha())) {
                    jdbc.update("UPDATE knowledge_foreshadows SET base_content_sha = ?, updated_at = ? WHERE id = ?",
                            view.contentSha(), now, row.id());
                }
            } else {
                jdbc.update("INSERT INTO knowledge_foreshadows(id, book_id, chapter_id, content, quote, strength, "
                                + "status, origin, base_content_sha, created_at, updated_at) "
                                + "VALUES (?, ?, ?, ?, ?, ?, 'suspected', 'model', ?, ?, ?)",
                        UUID.randomUUID().toString(), bookId, view.chapterId(), content, quote, strength,
                        view.contentSha(), now, now);
            }
        }
        List<ForeshadowView> result = new ArrayList<>();
        for (ForeshadowRow row : jdbc.query("SELECT * FROM knowledge_foreshadows WHERE book_id = ? "
                + "ORDER BY created_at, id", KnowledgeService::mapForeshadow, bookId)) {
            ChapterService.Chapter chapter = row.chapterId() == null ? null : chapterMap.get(row.chapterId());
            String content = row.chapterId() == null ? null : analysis.chapterContent(bookId, row.chapterId());
            JsonNode evidence = null;
            boolean unsupported = false;
            boolean stale = false;
            if (row.chapterId() != null) {
                if (content == null) {
                    stale = true;
                    unsupported = !row.quote().isEmpty();
                } else {
                    stale = !row.baseContentSha().equals(AnalysisService.sha(content));
                    int start = row.quote().isEmpty() ? -1 : content.indexOf(row.quote());
                    if (start >= 0) {
                        evidence = mapper.createObjectNode().put("start", start)
                                .put("end", start + row.quote().length());
                    } else {
                        unsupported = !row.quote().isEmpty();
                    }
                }
            }
            result.add(new ForeshadowView(row.id(), row.chapterId(), chapter == null ? "" : chapter.title(),
                    chapter == null ? 0 : chapter.position(), row.content(), row.quote(), evidence, unsupported,
                    row.strength(), row.status(), row.origin(), stale, row.createdAt(), row.updatedAt()));
        }
        result.sort(Comparator.comparingInt(ForeshadowView::position).thenComparing(ForeshadowView::createdAt));
        return result;
    }

    @Transactional
    public ForeshadowView createForeshadow(String bookId, String content, String chapterId, String quote,
                                           Integer strength) {
        String clean = content.trim();
        if (clean.isEmpty()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_FORESHADOW", "伏笔内容不能为空");
        }
        String chapter = resolveChapter(bookId, chapterId);
        String baseSha = chapter == null ? "" : AnalysisService.sha(analysis.chapterContent(bookId, chapter));
        String id = UUID.randomUUID().toString();
        String now = Instant.now().toString();
        jdbc.update("INSERT INTO knowledge_foreshadows(id, book_id, chapter_id, content, quote, strength, "
                        + "status, origin, base_content_sha, created_at, updated_at) "
                        + "VALUES (?, ?, ?, ?, ?, ?, 'confirmed', 'user', ?, ?, ?)",
                id, bookId, chapter, clean, quote == null ? "" : quote, strength == null ? 3 : strength,
                baseSha, now, now);
        return foreshadow(bookId, id);
    }

    @Transactional
    public ForeshadowView decide(String bookId, String foreshadowId, String decision) {
        requireForeshadow(bookId, foreshadowId);
        jdbc.update("UPDATE knowledge_foreshadows SET status = ?, updated_at = ? WHERE id = ?",
                decision, Instant.now().toString(), foreshadowId);
        return foreshadow(bookId, foreshadowId);
    }

    @Transactional
    public ForeshadowView updateForeshadow(String bookId, String foreshadowId, String content, String chapterId,
                                           String quote, Integer strength, String status) {
        ForeshadowRow row = requireForeshadow(bookId, foreshadowId);
        String clean = content == null ? row.content() : content.trim();
        if (clean.isEmpty()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_FORESHADOW", "伏笔内容不能为空");
        }
        String chapter = chapterId == null ? row.chapterId() : resolveChapter(bookId, chapterId);
        String baseSha = row.baseContentSha();
        if (chapterId != null) {
            baseSha = chapter == null ? "" : AnalysisService.sha(analysis.chapterContent(bookId, chapter));
        }
        jdbc.update("UPDATE knowledge_foreshadows SET content = ?, chapter_id = ?, quote = ?, strength = ?, "
                        + "status = ?, base_content_sha = ?, updated_at = ? WHERE id = ?",
                clean, chapter, quote == null ? row.quote() : quote, strength == null ? row.strength() : strength,
                status == null ? row.status() : status, baseSha, Instant.now().toString(), foreshadowId);
        return foreshadow(bookId, foreshadowId);
    }

    @Transactional
    public void deleteForeshadow(String bookId, String foreshadowId) {
        requireForeshadow(bookId, foreshadowId);
        jdbc.update("DELETE FROM knowledge_foreshadows WHERE id = ?", foreshadowId);
    }

    private ForeshadowView foreshadow(String bookId, String id) {
        return foreshadows(bookId).stream().filter(view -> view.id().equals(id)).findFirst()
                .orElseThrow(() -> new ApiException(HttpStatus.NOT_FOUND, "FORESHADOW_NOT_FOUND", "伏笔不存在"));
    }

    private CharacterCard card(String bookId, String id) {
        return characters(bookId).stream().filter(view -> view.id().equals(id)).findFirst()
                .orElseThrow(() -> new ApiException(HttpStatus.NOT_FOUND, "CHARACTER_NOT_FOUND", "人物档案不存在"));
    }

    private CharacterRow requireCharacter(String bookId, String id) {
        var rows = jdbc.query("SELECT * FROM knowledge_characters WHERE book_id = ? AND id = ?",
                this::mapCharacter, bookId, id);
        if (rows.isEmpty()) {
            throw new ApiException(HttpStatus.NOT_FOUND, "CHARACTER_NOT_FOUND", "人物档案不存在");
        }
        return rows.get(0);
    }

    private ForeshadowRow requireForeshadow(String bookId, String id) {
        var rows = jdbc.query("SELECT * FROM knowledge_foreshadows WHERE book_id = ? AND id = ?",
                KnowledgeService::mapForeshadow, bookId, id);
        if (rows.isEmpty()) {
            throw new ApiException(HttpStatus.NOT_FOUND, "FORESHADOW_NOT_FOUND", "伏笔不存在");
        }
        return rows.get(0);
    }

    private String resolveChapter(String bookId, String chapterId) {
        if (chapterId == null || chapterId.isBlank()) return null;
        Integer count = jdbc.queryForObject("SELECT COUNT(*) FROM chapters WHERE id = ? AND book_id = ?",
                Integer.class, chapterId, bookId);
        if (count == null || count == 0) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "CHAPTER_NOT_FOUND", "归属章节不存在");
        }
        return chapterId;
    }

    private Map<String, ChapterService.Chapter> chapterMap(String bookId) {
        return chapters.list(bookId).stream()
                .collect(Collectors.toMap(ChapterService.Chapter::id, Function.identity()));
    }

    private List<CharacterRow> characterRows(String bookId) {
        return jdbc.query("SELECT * FROM knowledge_characters WHERE book_id = ? ORDER BY created_at, id",
                this::mapCharacter, bookId);
    }

    private static Iterable<JsonNode> mentions(List<AnalysisService.ChapterView> views) {
        List<JsonNode> all = new ArrayList<>();
        for (AnalysisService.ChapterView view : views) all.addAll(mentionList(view.result()));
        return all;
    }

    private static List<JsonNode> mentionList(JsonNode result) {
        List<JsonNode> list = new ArrayList<>();
        JsonNode characters = result.get("characters");
        if (characters != null && characters.isArray()) characters.forEach(list::add);
        return list;
    }

    private List<String> cleanAliases(List<String> aliases, String name) {
        LinkedHashSet<String> clean = new LinkedHashSet<>();
        if (aliases != null) {
            for (String alias : aliases) {
                String trimmed = alias == null ? "" : alias.trim();
                if (!trimmed.isEmpty() && !trimmed.equals(name)) clean.add(trimmed);
            }
        }
        return new ArrayList<>(clean);
    }

    private String writeJson(List<String> values) {
        try {
            return mapper.writeValueAsString(values);
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.INTERNAL_SERVER_ERROR, "INTERNAL_ERROR", "别名序列化失败");
        }
    }

    private List<String> readAliases(String raw) {
        try {
            return mapper.readValue(raw, mapper.getTypeFactory()
                    .constructCollectionType(List.class, String.class));
        } catch (Exception exception) {
            return List.of();
        }
    }

    private CharacterRow mapCharacter(java.sql.ResultSet row, int index) throws java.sql.SQLException {
        String aliasesJson = row.getString("aliases");
        return new CharacterRow(row.getString("id"), row.getString("name"), readAliases(aliasesJson),
                row.getString("identity"), row.getInt("user_confirmed") == 1, row.getString("status"),
                aliasesJson, row.getString("created_at"), row.getString("updated_at"));
    }

    private static ForeshadowRow mapForeshadow(java.sql.ResultSet row, int index) throws java.sql.SQLException {
        return new ForeshadowRow(row.getString("id"), row.getString("chapter_id"), row.getString("content"),
                row.getString("quote") == null ? "" : row.getString("quote"), row.getInt("strength"),
                row.getString("status"), row.getString("origin"), row.getString("base_content_sha"),
                row.getString("created_at"), row.getString("updated_at"));
    }

    private record CharacterRow(String id, String name, List<String> aliases, String identity, boolean userConfirmed,
                                String status, String aliasesJson, String createdAt, String updatedAt) { }

    private record ForeshadowRow(String id, String chapterId, String content, String quote, int strength,
                                 String status, String origin, String baseContentSha,
                                 String createdAt, String updatedAt) { }

    public record Appearance(String chapterId, int position, String title, String note, String quote,
                             JsonNode evidence, boolean unsupported, boolean stale) { }

    public record CharacterCard(String id, String name, List<String> aliases, String identity, boolean userConfirmed,
                                Appearance firstAppearance, Appearance lastAppearance, List<Appearance> appearances,
                                boolean stale, String createdAt, String updatedAt) { }

    public record ForeshadowView(String id, String chapterId, String chapterTitle, int position, String content,
                                 String quote, JsonNode evidence, boolean unsupported, int strength, String status,
                                 String origin, boolean stale, String createdAt, String updatedAt) { }
}