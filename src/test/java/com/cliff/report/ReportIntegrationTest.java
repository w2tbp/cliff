package com.cliff.report;

import com.cliff.analysis.application.AnalysisService;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.io.IOException;
import java.net.CookieManager;
import java.net.CookiePolicy;
import java.net.URLEncoder;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Duration;
import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.test.context.ActiveProfiles;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;

import static org.assertj.core.api.Assertions.assertThat;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT,
        properties = "cliff.auth-attempts-per-window=1000")
@ActiveProfiles("dev")
class ReportIntegrationTest {
    static final String PASSWORD = "local-test-password-2026";
    static final Path DATA = temporaryDirectory();
    static final ObjectMapper MAPPER = new ObjectMapper();

    static final String VALID_ANALYSIS = """
            {"summary":"翠翠在河边等船，故事缓缓铺开。","function":"推进","viewpoint":"第三人称",\
            "events":[{"content":"翠翠在河边等船","claimType":"fact","quote":"翠翠在河边等船。"}],\
            "characters":[{"name":"翠翠","note":"在河边等船","quote":"翠翠在河边等船。"}],\
            "conflict":null,\
            "emotion":{"from":"平静","to":"期待","trigger":"等船","quote":"翠翠在河边等船。"},\
            "hook":{"content":"船会不会来","strength":3,"quote":"翠翠在河边等船。"}}""";

    @LocalServerPort int port;
    @Autowired JdbcTemplate jdbc;
    @Autowired PasswordEncoder passwords;

    @DynamicPropertySource
    static void properties(DynamicPropertyRegistry registry) {
        registry.add("cliff.data-dir", DATA::toString);
    }

    @BeforeEach
    void reset() {
        for (String table : new String[] {"report_edits", "chapter_analysis_edits", "knowledge_characters",
                "knowledge_foreshadows", "chapter_analyses", "analysis_tasks", "analysis_cache", "model_settings",
                "chapters", "sources", "books", "accounts", "SPRING_SESSION_ATTRIBUTES", "SPRING_SESSION"}) {
            jdbc.update("DELETE FROM " + table);
        }
    }

    @Test
    void reportCoversAllChaptersWithRefsAndEditOverlay() throws Exception {
        var client = bootstrap("reporter");
        String bookId = seededBook(client, "报告样本", 4, 3);
        var report = json(client.get("/api/v1/books/" + bookId + "/report"));
        assertThat(report.get("chapterTable")).hasSize(4);
        assertThat(report.get("analyzedCount").asInt()).isEqualTo(3);
        assertThat(report.get("chapterTable").get(3).get("analyzed").asBoolean()).isFalse();
        assertThat(report.get("stages")).hasSize(1);
        assertThat(report.get("conclusions").size()).isBetween(3, 5);
        for (JsonNode conclusion : report.get("conclusions")) {
            assertThat(conclusion.get("refs").size()).isPositive();
            for (JsonNode ref : conclusion.get("refs")) {
                assertThat(ref.get("chapterId").asText()).isNotBlank();
            }
        }
        assertThat(report.get("characters").get(0).get("name").asText()).isEqualTo("翠翠");
        assertThat(report.get("mainEvents").size()).isPositive();

        var shadows = json(client.get("/api/v1/books/" + bookId + "/knowledge/foreshadows"));
        json(client.post("/api/v1/books/" + bookId + "/knowledge/foreshadows/" + shadows.get(1).get("id").asText()
                + "/decide", Map.of("decision", "confirmed")));
        report = json(client.get("/api/v1/books/" + bookId + "/report"));
        assertThat(report.get("foreshadows")).hasSize(1);

        String autoSynopsis = report.get("synopsis").asText();
        var edited = json(client.put("/api/v1/books/" + bookId + "/report/edit", Map.of(
                "synopsis", "用户改写的全书梗概。",
                "stages", List.of(Map.of("index", 0, "summary", "用户改写的阶段摘要。")),
                "conclusions", List.of(Map.of("index", 0, "text", "用户改写的结论。")))));
        assertThat(edited.get("synopsis").asText()).isEqualTo("用户改写的全书梗概。");
        assertThat(edited.get("stages").get(0).get("summary").asText()).isEqualTo("用户改写的阶段摘要。");
        assertThat(edited.get("conclusions").get(0).get("text").asText()).isEqualTo("用户改写的结论。");
        assertThat(edited.get("conclusions").get(0).get("refs").size()).isPositive();
        assertThat(edited.get("editedAt").isNull()).isFalse();
        assertThat(json(client.get("/api/v1/books/" + bookId + "/report")).get("synopsis").asText())
                .isEqualTo("用户改写的全书梗概。");
        assertThat(client.put("/api/v1/books/" + bookId + "/report/edit",
                Map.of("synopsis", "  ")).statusCode()).isEqualTo(400);

        var restored = json(client.delete("/api/v1/books/" + bookId + "/report/edit"));
        assertThat(restored.get("synopsis").asText()).isEqualTo(autoSynopsis);
        assertThat(restored.get("editedAt").isNull()).isTrue();
    }

    @Test
    void exportDefaultsExcludeQuotesAndExcerptsAndFlagsIncludeThem() throws Exception {
        var client = bootstrap("exporter");
        String bookId = seededBook(client, "导出样本", 3, 3);
        var plainMd = client.get("/api/v1/books/" + bookId + "/export/report.md");
        assertThat(plainMd.statusCode()).isEqualTo(200);
        assertThat(plainMd.headers().firstValue("Content-Type").orElseThrow())
                .contains("text/markdown").contains("UTF-8");
        assertThat(plainMd.headers().firstValue("Content-Disposition").orElseThrow())
                .contains("attachment").contains("filename*=UTF-8''").contains("%E5%AF%BC%E5%87%BA");
        assertThat(plainMd.body()).contains("《导出样本》拆书报告").contains("## 章节功能表")
                .doesNotContain("翠翠在河边等船。").doesNotContain("短摘录 |");
        var plainJson = client.get("/api/v1/books/" + bookId + "/export/data.json");
        assertThat(plainJson.body()).doesNotContain("\"quote\"").doesNotContain("\"excerpt\"")
                .contains("\"chapterAnalyses\"").contains("\"characters\"").contains("\"foreshadows\"");

        var richMd = client.get("/api/v1/books/" + bookId + "/export/report.md?quotes=true&excerpts=true");
        assertThat(richMd.body()).contains("引用：翠翠在河边等船。").contains("短摘录 |");
        var richJson = MAPPER.readTree(client.get("/api/v1/books/" + bookId + "/export/data.json?quotes=true&excerpts=true").body());
        assertThat(richJson.get("options").get("quotes").asBoolean()).isTrue();
        JsonNode first = richJson.get("chapterAnalyses").get(0);
        assertThat(first.get("excerpt").asText().length()).isLessThanOrEqualTo(60);
        assertThat(first.get("result").get("events").get(0).get("quote").asText()).isEqualTo("翠翠在河边等船。");
    }

    @Test
    void deleteBookRemovesRowsFilesAndCache() throws Exception {
        var client = bootstrap("deleter");
        String bookId = seededBook(client, "删除样本", 3, 3);
        String otherBook = seededBook(client, "保留样本", 2, 2);
        String cacheKey = jdbc.queryForObject("SELECT cache_key FROM chapter_analyses WHERE book_id = ? LIMIT 1",
                String.class, bookId);
        Path files = DATA.resolve("private/texts/" + bookId);
        assertThat(files).exists();
        assertThat(client.delete("/api/v1/books/" + bookId).statusCode()).isEqualTo(204);
        assertThat(client.get("/api/v1/books/" + bookId).statusCode()).isEqualTo(404);
        for (String table : new String[] {"chapters", "chapter_analyses", "chapter_analysis_edits",
                "analysis_tasks", "knowledge_characters", "knowledge_foreshadows", "report_edits"}) {
            assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM " + table + " WHERE book_id = ?",
                    Integer.class, bookId)).isZero();
        }
        assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM analysis_cache WHERE cache_key = ?",
                Integer.class, cacheKey)).isZero();
        assertThat(files).doesNotExist();
        assertThat(client.get("/api/v1/books/" + otherBook + "/report").statusCode()).isEqualTo(200);
    }

    @Test
    void reportExportAndDeleteEnforceOwnership() throws Exception {
        var client = bootstrap("owner");
        String bookId = seededBook(client, "越权样本", 2, 2);
        var stranger = new Client();
        jdbc.update("INSERT INTO accounts(id, username, password_hash, created_at) VALUES (?, ?, ?, ?)",
                UUID.randomUUID().toString(), "stranger", passwords.encode(PASSWORD), Instant.now().toString());
        assertThat(stranger.post("/api/v1/auth/login", Map.of("username", "stranger", "password", PASSWORD))
                .statusCode()).isEqualTo(200);
        var anonymous = new Client();
        for (Client other : new Client[] {stranger, anonymous}) {
            int expected = other == anonymous ? 401 : 403;
            assertThat(other.get("/api/v1/books/" + bookId + "/report").statusCode()).isEqualTo(expected);
            assertThat(other.put("/api/v1/books/" + bookId + "/report/edit",
                    Map.of("synopsis", "x")).statusCode()).isEqualTo(expected);
            assertThat(other.delete("/api/v1/books/" + bookId + "/report/edit").statusCode()).isEqualTo(expected);
            assertThat(other.get("/api/v1/books/" + bookId + "/export/report.md").statusCode()).isEqualTo(expected);
            assertThat(other.get("/api/v1/books/" + bookId + "/export/data.json").statusCode()).isEqualTo(expected);
            assertThat(other.delete("/api/v1/books/" + bookId).statusCode()).isEqualTo(expected);
        }
    }

    @Test
    void performanceBudgetsForExportReportAndSearch() throws Exception {
        var client = bootstrap("perf");
        String bookId = seededBook(client, "五百章", 500, 500);
        long start = System.nanoTime();
        var export = client.get("/api/v1/books/" + bookId + "/export/data.json?quotes=true&excerpts=true");
        long exportMs = (System.nanoTime() - start) / 1_000_000;
        assertThat(export.statusCode()).isEqualTo(200);
        assertThat(exportMs).as("500 章导出耗时应 ≤5000ms，实际 %sms", exportMs).isLessThan(5000);
        start = System.nanoTime();
        var report = client.get("/api/v1/books/" + bookId + "/report");
        long reportMs = (System.nanoTime() - start) / 1_000_000;
        assertThat(report.statusCode()).isEqualTo(200);
        assertThat(json(report).get("chapterTable")).hasSize(500);
        assertThat(reportMs).as("100+ 章报告聚合耗时应 ≤120000ms，实际 %sms", reportMs).isLessThan(120_000);

        String bigBook = seededBook(client, "百万字", 100, 0, 10_000);
        start = System.nanoTime();
        var search = client.get("/api/v1/books/" + bigBook + "/search?q="
                + URLEncoder.encode("翠翠", StandardCharsets.UTF_8));
        long searchMs = (System.nanoTime() - start) / 1_000_000;
        assertThat(search.statusCode()).isEqualTo(200);
        assertThat(json(search).get("total").asInt()).isPositive();
        assertThat(searchMs).as("百万字搜索首结果应 <500ms，实际 %sms", searchMs).isLessThan(500);
    }

    private Client bootstrap(String username) throws Exception {
        var client = new Client();
        assertThat(client.post("/api/v1/auth/register", Map.of("username", username, "password", PASSWORD)).statusCode())
                .isEqualTo(201);
        return client;
    }

    private String seededBook(Client client, String title, int chapterCount, int analyzedCount) throws Exception {
        return seededBook(client, title, chapterCount, analyzedCount, 120);
    }

    private String seededBook(Client client, String title, int chapterCount, int analyzedCount, int bodyChars)
            throws Exception {
        String bookId = json(client.post("/api/v1/books", Map.of("title", title, "author", "测试")))
                .get("id").asText();
        String ownerId = jdbc.queryForObject("SELECT owner_id FROM books WHERE id = ?", String.class, bookId);
        StringBuilder text = new StringBuilder();
        String taskId = UUID.randomUUID().toString();
        String now = Instant.now().toString();
        jdbc.update("INSERT INTO analysis_tasks(id, book_id, owner_id, status, model, prompt_version, estimate, "
                        + "total_chapters, created_at, updated_at) VALUES (?, ?, ?, 'completed', 'mock', 'v1', 0, ?, ?, ?)",
                taskId, bookId, ownerId, chapterCount, now, now);
        Path directory = DATA.resolve("private/texts/" + bookId);
        Files.createDirectories(directory);
        for (int index = 0; index < chapterCount; index++) {
            String chapterTitle = "第" + (index + 1) + "章 测试";
            String content = chapterTitle + "\n" + "翠翠在河边等船。".repeat(bodyChars / 8 + 1) + "\n";
            int startOffset = text.length();
            text.append(content);
            String chapterId = UUID.randomUUID().toString();
            int count = (int) content.chars().filter(c -> !Character.isWhitespace(c)).count();
            jdbc.update("INSERT INTO chapters(id, book_id, position, title, start_offset, end_offset, char_count, "
                            + "confidence, abnormal, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, 'manual', '', ?)",
                    chapterId, bookId, index, chapterTitle, startOffset, text.length(), count, now);
            if (index < analyzedCount) {
                jdbc.update("INSERT INTO chapter_analyses(id, task_id, book_id, chapter_id, position, title, "
                                + "status, cache_key, result_json, updated_at, content_sha) "
                                + "VALUES (?, ?, ?, ?, ?, ?, 'done', ?, ?, ?, ?)",
                        UUID.randomUUID().toString(), taskId, bookId, chapterId, index, chapterTitle,
                        "cache-" + chapterId, VALID_ANALYSIS, now, AnalysisService.sha(content));
            }
        }
        Files.writeString(directory.resolve("working.txt"), text.toString(), StandardCharsets.UTF_8);
        return bookId;
    }

    private JsonNode json(HttpResponse<String> response) throws Exception {
        return MAPPER.readTree(response.body()).path("data");
    }

    private JsonNode error(HttpResponse<String> response) throws Exception {
        return MAPPER.readTree(response.body());
    }

    private static Path temporaryDirectory() {
        try {
            return Files.createTempDirectory("cliff-report-test-");
        } catch (IOException exception) {
            throw new ExceptionInInitializerError(exception);
        }
    }

    private class Client {
        final CookieManager cookies = new CookieManager(null, CookiePolicy.ACCEPT_ALL);
        final HttpClient http = HttpClient.newBuilder()
                .cookieHandler(cookies).connectTimeout(Duration.ofSeconds(10)).build();

        HttpResponse<String> get(String path) throws Exception {
            return http.send(HttpRequest.newBuilder(uri(path)).timeout(Duration.ofSeconds(60)).GET().build(),
                    HttpResponse.BodyHandlers.ofString());
        }

        HttpResponse<String> post(String path, Object body) throws Exception {
            return send(withCsrf(HttpRequest.newBuilder(uri(path)))
                    .header("Content-Type", "application/json")
                    .POST(HttpRequest.BodyPublishers.ofString(MAPPER.writeValueAsString(body))).build());
        }

        HttpResponse<String> put(String path, Object body) throws Exception {
            return send(withCsrf(HttpRequest.newBuilder(uri(path)))
                    .header("Content-Type", "application/json")
                    .PUT(HttpRequest.BodyPublishers.ofString(MAPPER.writeValueAsString(body))).build());
        }

        HttpResponse<String> delete(String path) throws Exception {
            return send(withCsrf(HttpRequest.newBuilder(uri(path))).DELETE().build());
        }

        private HttpRequest.Builder withCsrf(HttpRequest.Builder builder) throws Exception {
            return builder.header("X-CSRF-TOKEN", csrf());
        }

        private String csrf() throws Exception {
            return json(get("/api/v1/auth/csrf")).get("token").asText();
        }

        private HttpResponse<String> send(HttpRequest request) {
            try {
                return http.send(request, HttpResponse.BodyHandlers.ofString());
            } catch (Exception exception) {
                throw new RuntimeException(exception);
            }
        }

        URI uri(String path) {
            return URI.create("http://127.0.0.1:" + port + path);
        }
    }
}