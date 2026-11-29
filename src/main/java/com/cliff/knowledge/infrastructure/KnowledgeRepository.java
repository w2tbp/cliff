package com.cliff.knowledge.infrastructure;

import com.cliff.common.api.ApiException;
import com.cliff.knowledge.domain.CharacterRecord;
import com.cliff.knowledge.domain.ForeshadowRecord;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.util.List;
import java.util.Optional;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Repository;

@Repository
public class KnowledgeRepository {
    private final JdbcTemplate jdbc;
    private final ObjectMapper mapper;

    public KnowledgeRepository(JdbcTemplate jdbc, ObjectMapper mapper) {
        this.jdbc = jdbc;
        this.mapper = mapper;
    }

    public List<CharacterRecord> characters(String bookId) {
        return jdbc.query("SELECT * FROM knowledge_characters WHERE book_id = ? ORDER BY created_at, id",
                this::mapCharacter, bookId);
    }

    public Optional<CharacterRecord> findCharacter(String bookId, String id) {
        return jdbc.query("SELECT * FROM knowledge_characters WHERE book_id = ? AND id = ?",
                this::mapCharacter, bookId, id).stream().findFirst();
    }

    public Optional<CharacterRecord> findCharacterByName(String bookId, String name) {
        return jdbc.query("SELECT * FROM knowledge_characters WHERE book_id = ? AND name = ?",
                this::mapCharacter, bookId, name).stream().findFirst();
    }

    public int countCharactersNamed(String bookId, String name, String excludeId) {
        return jdbc.queryForObject("SELECT COUNT(*) FROM knowledge_characters "
                + "WHERE book_id = ? AND name = ? AND id <> ?", Integer.class, bookId, name, excludeId);
    }

    public void insertCharacter(String id, String bookId, String name, List<String> aliases, String identity,
                                boolean userConfirmed, String status, String now) {
        jdbc.update("INSERT INTO knowledge_characters(id, book_id, name, aliases, identity, user_confirmed, "
                        + "status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
                id, bookId, name, writeAliases(aliases), identity, userConfirmed ? 1 : 0, status, now, now);
    }

    public void reactivateCharacter(String id, List<String> aliases, String identity, String now) {
        jdbc.update("UPDATE knowledge_characters SET status = 'active', merged_into = NULL, aliases = ?, "
                + "identity = ?, user_confirmed = 1, updated_at = ? WHERE id = ?",
                writeAliases(aliases), identity, now, id);
    }

    public void updateCharacter(String id, String name, List<String> aliases, String identity,
                                boolean userConfirmed, String now) {
        jdbc.update("UPDATE knowledge_characters SET name = ?, aliases = ?, identity = ?, user_confirmed = ?, "
                        + "updated_at = ? WHERE id = ?",
                name, writeAliases(aliases), identity, userConfirmed ? 1 : 0, now, id);
    }

    public void updateAliases(String id, List<String> aliases, String now) {
        jdbc.update("UPDATE knowledge_characters SET aliases = ?, updated_at = ? WHERE id = ?",
                writeAliases(aliases), now, id);
    }

    public void mergeInto(String sourceId, String targetId, String now) {
        jdbc.update("UPDATE knowledge_characters SET status = 'merged', merged_into = ?, updated_at = ? WHERE id = ?",
                targetId, now, sourceId);
    }

    public void updateCharacterStatus(String id, String status, String now) {
        jdbc.update("UPDATE knowledge_characters SET status = ?, updated_at = ? WHERE id = ?", status, now, id);
    }

    public List<ForeshadowRecord> foreshadows(String bookId) {
        return jdbc.query("SELECT * FROM knowledge_foreshadows WHERE book_id = ? ORDER BY created_at, id",
                KnowledgeRepository::mapForeshadow, bookId);
    }

    public List<ForeshadowRecord> modelForeshadows(String bookId) {
        return jdbc.query("SELECT * FROM knowledge_foreshadows WHERE book_id = ? AND origin = 'model'",
                KnowledgeRepository::mapForeshadow, bookId);
    }

    public Optional<ForeshadowRecord> findForeshadow(String bookId, String id) {
        return jdbc.query("SELECT * FROM knowledge_foreshadows WHERE book_id = ? AND id = ?",
                KnowledgeRepository::mapForeshadow, bookId, id).stream().findFirst();
    }

    public void insertForeshadow(String id, String bookId, String chapterId, String content, String quote,
                                 int strength, String status, String origin, String baseContentSha, String now) {
        jdbc.update("INSERT INTO knowledge_foreshadows(id, book_id, chapter_id, content, quote, strength, "
                        + "status, origin, base_content_sha, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
                id, bookId, chapterId, content, quote, strength, status, origin, baseContentSha, now, now);
    }

    public void updateBaseSha(String id, String baseContentSha, String now) {
        jdbc.update("UPDATE knowledge_foreshadows SET base_content_sha = ?, updated_at = ? WHERE id = ?",
                baseContentSha, now, id);
    }

    public void updateForeshadow(String id, String content, String chapterId, String quote, int strength,
                                 String status, String baseContentSha, String now) {
        jdbc.update("UPDATE knowledge_foreshadows SET content = ?, chapter_id = ?, quote = ?, strength = ?, "
                        + "status = ?, base_content_sha = ?, updated_at = ? WHERE id = ?",
                content, chapterId, quote, strength, status, baseContentSha, now, id);
    }

    public void updateForeshadowStatus(String id, String status, String now) {
        jdbc.update("UPDATE knowledge_foreshadows SET status = ?, updated_at = ? WHERE id = ?", status, now, id);
    }

    public void deleteForeshadow(String id) {
        jdbc.update("DELETE FROM knowledge_foreshadows WHERE id = ?", id);
    }

    private CharacterRecord mapCharacter(ResultSet row, int index) throws SQLException {
        return new CharacterRecord(row.getString("id"), row.getString("name"), readAliases(row.getString("aliases")),
                row.getString("identity"), row.getInt("user_confirmed") == 1, row.getString("status"),
                row.getString("created_at"), row.getString("updated_at"));
    }

    private static ForeshadowRecord mapForeshadow(ResultSet row, int index) throws SQLException {
        return new ForeshadowRecord(row.getString("id"), row.getString("chapter_id"), row.getString("content"),
                row.getString("quote") == null ? "" : row.getString("quote"), row.getInt("strength"),
                row.getString("status"), row.getString("origin"), row.getString("base_content_sha"),
                row.getString("created_at"), row.getString("updated_at"));
    }

    private String writeAliases(List<String> aliases) {
        try {
            return mapper.writeValueAsString(aliases);
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.INTERNAL_SERVER_ERROR, "INTERNAL_ERROR", "别名序列化失败");
        }
    }

    private List<String> readAliases(String raw) {
        try {
            return mapper.readValue(raw, mapper.getTypeFactory().constructCollectionType(List.class, String.class));
        } catch (Exception exception) {
            return List.of();
        }
    }
}
