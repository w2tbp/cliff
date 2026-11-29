package com.cliff.storyboard;

import com.cliff.analysis.application.AnalysisService;
import com.cliff.ai.domain.ModelEndpointGuard;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.net.CookieManager;
import java.net.CookiePolicy;
import java.net.InetAddress;
import java.net.InetSocketAddress;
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
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicInteger;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Primary;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.test.context.ActiveProfiles;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;

import static org.assertj.core.api.Assertions.assertThat;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT,
        properties = "cliff.auth-attempts-per-window=1000")
@ActiveProfiles("dev")
class StoryboardIntegrationTest {
    static final String PASSWORD = "local-test-password-2026";
    static final String API_KEY = "sk-cliff-storyboard-test-2026";
    static final Path DATA = temporaryDirectory();
    static final ObjectMapper MAPPER = new ObjectMapper();
    static final HttpServer MOCK = startMockServer();
    static final String MOCK_URL = "http://127.0.0.1:" + MOCK.getAddress().getPort();
    static final AtomicInteger CALLS = new AtomicInteger();
    static volatile long delayMs;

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

    @TestConfiguration
    static class MockGuardConfig {
        @Bean
        @Primary
        ModelEndpointGuard mockGuard() {
            return new ModelEndpointGuard(host -> new InetAddress[] {
                    InetAddress.getByAddress(new byte[] {93, (byte) 184, (byte) 216, 34})}, true);
        }
    }

    @DynamicPropertySource
    static void properties(DynamicPropertyRegistry registry) {
        registry.add("cliff.data-dir", DATA::toString);
    }

    @BeforeEach
    void reset() {
        for (String table : new String[] {"storyboard_edits", "storyboard_tasks", "report_edits",
                "chapter_analysis_edits", "knowledge_characters", "knowledge_foreshadows", "chapter_analyses",
                "analysis_tasks", "analysis_cache", "model_settings", "chapters", "sources", "books", "accounts",
                "SPRING_SESSION_ATTRIBUTES", "SPRING_SESSION"}) {
            jdbc.update("DELETE FROM " + table);
        }
        CALLS.set(0);
        delayMs = 0;
    }

    @Test
    void generatesSceneBoardAndEditsThreads() throws Exception {
        var client = bootstrap("storyboarder");
        configureModel(client);
        String bookId = seededBook(client, "故事板样本", 4, 4);

        var empty = json(client.get("/api/v1/books/" + bookId + "/storyboard"));
        assertThat(empty.get("ready").asBoolean()).isTrue();
        assertThat(empty.get("totalChapters").asInt()).isEqualTo(4);
        assertThat(empty.get("analyzedChapters").asInt()).isEqualTo(4);
        assertThat(empty.get("task").isNull()).isTrue();
        assertThat(empty.get("board").isNull()).isTrue();

        var estimate = json(client.post("/api/v1/books/" + bookId + "/storyboard/estimate", Map.of()));
        assertThat(estimate.get("chapters").asInt()).isEqualTo(4);
        assertThat(estimate.get("analyzedChapters").asInt()).isEqualTo(4);
        assertThat(estimate.get("calls").asInt()).isEqualTo(2);
        assertThat(estimate.get("cost").asDouble()).isPositive();
        assertThat(estimate.get("model").asText()).isEqualTo("deepseek-chat");

        var started = json(client.post("/api/v1/books/" + bookId + "/storyboard/start", Map.of()));
        assertThat(started.get("status").asText()).isEqualTo("running");
        assertThat(started.get("totalCalls").asInt()).isEqualTo(2);

        var view = awaitStatus(client, bookId, "completed");
        var task = view.get("task");
        assertThat(task.get("doneCalls").asInt()).isEqualTo(2);
        assertThat(task.get("inputTokens").asInt()).isPositive();
        assertThat(task.get("outputTokens").asInt()).isPositive();
        assertThat(task.get("cost").asDouble()).isPositive();

        var board = view.get("board");
        assertThat(board.get("stale").asBoolean()).isFalse();
        assertThat(board.get("editedAt").isNull()).isTrue();
        assertThat(board.get("generatedAt").asText()).isNotBlank();
        JsonNode lanes = board.get("lanes");
        assertThat(lanes).hasSize(2);
        assertThat(lanes.get(0).get("id").asText()).isEqualTo("l1");
        assertThat(lanes.get(0).get("name").asText()).isEqualTo("主线");
        assertThat(lanes.get(1).get("name").asText()).isEqualTo("暗线");
        JsonNode scenes = board.get("scenes");
        assertThat(scenes).hasSize(2);
        JsonNode first = scenes.get(0);
        assertThat(first.get("fromChapter").asInt()).isEqualTo(1);
        assertThat(first.get("toChapter").asInt()).isEqualTo(2);
        assertThat(first.get("lane").asText()).isEqualTo("l1");
        assertThat(first.get("conflict").asText()).isNotBlank();
        assertThat(first.get("emotion").get("from").asText()).isNotBlank();
        assertThat(first.get("emotion").get("to").asText()).isNotBlank();
        assertThat(first.get("emotion").get("trigger").asText()).isNotBlank();
        assertThat(first.get("firstChapterId").asText())
                .isEqualTo(jdbc.queryForObject("SELECT id FROM chapters WHERE book_id = ? AND position = 0",
                        String.class, bookId));
        assertThat(scenes.get(1).get("lane").asText()).isEqualTo("l2");
        assertThat(scenes.get(1).get("firstChapterId").asText())
                .isEqualTo(jdbc.queryForObject("SELECT id FROM chapters WHERE book_id = ? AND position = 2",
                        String.class, bookId));

        var edited = json(client.put("/api/v1/books/" + bookId + "/storyboard/edit", Map.of(
                "lanes", List.of(
                        Map.of("id", "l1", "name", "复仇线"),
                        Map.of("id", "l2", "name", "暗线"),
                        Map.of("id", "l3", "name", "次线"),
                        Map.of("id", "l4", "name", "感情线")),
                "scenes", List.of(
                        Map.of("index", 0, "lane", "l4"),
                        Map.of("index", 1, "lane", "l2")))));
        assertThat(edited.get("board").get("editedAt").isNull()).isFalse();
        assertThat(edited.get("board").get("lanes")).hasSize(4);
        assertThat(edited.get("board").get("lanes").get(0).get("name").asText()).isEqualTo("复仇线");
        assertThat(edited.get("board").get("scenes").get(0).get("lane").asText()).isEqualTo("l4");
        assertThat(edited.get("board").get("scenes").get(1).get("lane").asText()).isEqualTo("l2");

        var persisted = json(client.get("/api/v1/books/" + bookId + "/storyboard"));
        assertThat(persisted.get("board").get("editedAt").isNull()).isFalse();
        assertThat(persisted.get("board").get("lanes").get(0).get("name").asText()).isEqualTo("复仇线");
        assertThat(persisted.get("board").get("scenes").get(0).get("lane").asText()).isEqualTo("l4");

        var badLane = client.put("/api/v1/books/" + bookId + "/storyboard/edit", Map.of(
                "lanes", List.of(Map.of("id", "l1", "name", "主线")),
                "scenes", List.of(Map.of("index", 0, "lane", "missing"), Map.of("index", 1, "lane", "l1"))));
        assertThat(badLane.statusCode()).isEqualTo(400);
        assertThat(error(badLane).get("errorCode").asText()).isEqualTo("INVALID_LANE");
        var duplicateName = client.put("/api/v1/books/" + bookId + "/storyboard/edit", Map.of(
                "lanes", List.of(Map.of("id", "l1", "name", "主线"), Map.of("id", "l2", "name", "主线")),
                "scenes", List.of(Map.of("index", 0, "lane", "l1"), Map.of("index", 1, "lane", "l2"))));
        assertThat(duplicateName.statusCode()).isEqualTo(400);
        assertThat(error(duplicateName).get("errorCode").asText()).isEqualTo("INVALID_LANE");
        var badScene = client.put("/api/v1/books/" + bookId + "/storyboard/edit", Map.of(
                "lanes", List.of(Map.of("id", "l1", "name", "主线")),
                "scenes", List.of(Map.of("index", 9, "lane", "l1"))));
        assertThat(badScene.statusCode()).isEqualTo(400);
        assertThat(error(badScene).get("errorCode").asText()).isEqualTo("INVALID_SCENE");

        var restored = json(client.delete("/api/v1/books/" + bookId + "/storyboard/edit"));
        assertThat(restored.get("board").get("editedAt").isNull()).isTrue();
        assertThat(restored.get("board").get("lanes")).hasSize(2);
        assertThat(restored.get("board").get("lanes").get(0).get("name").asText()).isEqualTo("主线");
        assertThat(restored.get("board").get("scenes").get(0).get("lane").asText()).isEqualTo("l1");
    }

    @Test
    void chunksLongBooksAndMergesContinuationScenes() throws Exception {
        var client = bootstrap("chunker");
        configureModel(client);
        String bookId = seededBook(client, "二十五章", 25, 25);

        var estimate = json(client.post("/api/v1/books/" + bookId + "/storyboard/estimate", Map.of()));
        assertThat(estimate.get("calls").asInt()).isEqualTo(3);

        json(client.post("/api/v1/books/" + bookId + "/storyboard/start", Map.of()));
        var view = awaitStatus(client, bookId, "completed");
        assertThat(CALLS.get()).isEqualTo(3);
        assertThat(view.get("task").get("doneCalls").asInt()).isEqualTo(3);

        JsonNode scenes = view.get("board").get("scenes");
        assertThat(scenes).hasSize(12);
        JsonNode merged = null;
        for (JsonNode scene : scenes) {
            if (scene.get("fromChapter").asInt() == 19) merged = scene;
        }
        assertThat(merged).isNotNull();
        assertThat(merged.get("toChapter").asInt()).isEqualTo(22);
        assertThat(merged.get("firstChapterId").asText())
                .isEqualTo(jdbc.queryForObject("SELECT id FROM chapters WHERE book_id = ? AND position = 18",
                        String.class, bookId));
        assertThat(scenes.get(0).get("fromChapter").asInt()).isEqualTo(1);
        assertThat(scenes.get(scenes.size() - 1).get("toChapter").asInt()).isEqualTo(25);
    }

    @Test
    void preflightBlocksMissingAndStaleAnalyses() throws Exception {
        var client = bootstrap("preflight");
        String bookId = seededBook(client, "未完成", 4, 3);
        var view = json(client.get("/api/v1/books/" + bookId + "/storyboard"));
        assertThat(view.get("ready").asBoolean()).isFalse();
        assertThat(view.get("missingAnalyses").asInt()).isEqualTo(1);
        assertThat(view.get("blockedReason").asText()).contains("未完成");
        var rejected = client.post("/api/v1/books/" + bookId + "/storyboard/start", Map.of());
        assertThat(rejected.statusCode()).isEqualTo(400);
        assertThat(error(rejected).get("errorCode").asText()).isEqualTo("MISSING_ANALYSES");
        assertThat(CALLS.get()).isZero();

        String complete = seededBook(client, "已失效", 2, 2);
        Files.writeString(workingPath(complete), workingText(complete).replace("船", "人"),
                StandardCharsets.UTF_8);
        var stale = json(client.get("/api/v1/books/" + complete + "/storyboard"));
        assertThat(stale.get("ready").asBoolean()).isFalse();
        assertThat(stale.get("staleAnalyses").asInt()).isEqualTo(2);
        var staleRejected = client.post("/api/v1/books/" + complete + "/storyboard/start", Map.of());
        assertThat(staleRejected.statusCode()).isEqualTo(400);
        assertThat(error(staleRejected).get("errorCode").asText()).isEqualTo("STALE_ANALYSES");
        assertThat(CALLS.get()).isZero();
    }

    @Test
    void mapsLegacyThreadBoardToLanes() throws Exception {
        var client = bootstrap("legacyboard");
        String bookId = seededBook(client, "旧看板", 2, 2);
        String ownerId = jdbc.queryForObject("SELECT owner_id FROM books WHERE id = ?", String.class, bookId);
        String now = Instant.now().toString();
        String result = """
                {"generatedAt":"2026-01-01T00:00:00Z","scenes":[\
                {"title":"旧场景一","summary":"第一幕","fromChapter":1,"toChapter":1,"thread":"hidden",\
                "conflict":"测试冲突","emotion":{"from":"平静","to":"紧张","trigger":"事件"}},\
                {"title":"旧场景二","summary":"第二幕","fromChapter":2,"toChapter":2,"thread":"main",\
                "conflict":"测试冲突","emotion":{"from":"紧张","to":"释然","trigger":"转折"}}]}""";
        jdbc.update("INSERT INTO storyboard_tasks(id, book_id, owner_id, status, model, prompt_version, estimate, "
                        + "total_calls, done_calls, cost, source_sha, result_json, created_at, updated_at) "
                        + "VALUES (?, ?, ?, 'completed', 'mock', 'v1', 0, 2, 2, 0, '', ?, ?, ?)",
                UUID.randomUUID().toString(), bookId, ownerId, result, now, now);

        var board = json(client.get("/api/v1/books/" + bookId + "/storyboard")).get("board");
        assertThat(board.get("lanes")).hasSize(3);
        assertThat(board.get("lanes").get(0).get("name").asText()).isEqualTo("主线");
        assertThat(board.get("lanes").get(1).get("name").asText()).isEqualTo("暗线");
        assertThat(board.get("lanes").get(2).get("name").asText()).isEqualTo("次线");
        assertThat(board.get("scenes").get(0).get("lane").asText()).isEqualTo("hidden");
        assertThat(board.get("scenes").get(1).get("lane").asText()).isEqualTo("main");
    }

    @Test
    void requiresModelKeyBeforeGeneration() throws Exception {
        var client = bootstrap("nokey");
        String bookId = seededBook(client, "无密钥", 2, 2);
        var rejected = client.post("/api/v1/books/" + bookId + "/storyboard/start", Map.of());
        assertThat(rejected.statusCode()).isEqualTo(400);
        assertThat(error(rejected).get("errorCode").asText()).isEqualTo("NO_MODEL_KEY");
        assertThat(client.put("/api/v1/books/" + bookId + "/storyboard/edit",
                Map.of("lanes", List.of(Map.of("id", "l1", "name", "主线")),
                        "scenes", List.of(Map.of("index", 0, "lane", "l1")))).statusCode())
                .isEqualTo(404);
    }

    @Test
    void storyboardEnforcesOwnership() throws Exception {
        var client = bootstrap("boardowner");
        String bookId = seededBook(client, "越权看板", 2, 2);
        var stranger = new Client();
        jdbc.update("INSERT INTO accounts(id, username, password_hash, created_at) VALUES (?, ?, ?, ?)",
                UUID.randomUUID().toString(), "boardstranger", passwords.encode(PASSWORD), Instant.now().toString());
        assertThat(stranger.post("/api/v1/auth/login", Map.of("username", "boardstranger", "password", PASSWORD))
                .statusCode()).isEqualTo(200);
        var anonymous = new Client();
        for (Client other : new Client[] {stranger, anonymous}) {
            int expected = other == anonymous ? 401 : 403;
            assertThat(other.get("/api/v1/books/" + bookId + "/storyboard").statusCode()).isEqualTo(expected);
            assertThat(other.post("/api/v1/books/" + bookId + "/storyboard/estimate", Map.of()).statusCode())
                    .isEqualTo(expected);
            assertThat(other.post("/api/v1/books/" + bookId + "/storyboard/start", Map.of()).statusCode())
                    .isEqualTo(expected);
            assertThat(other.put("/api/v1/books/" + bookId + "/storyboard/edit",
                    Map.of("lanes", List.of(Map.of("id", "l1", "name", "主线")),
                            "scenes", List.of(Map.of("index", 0, "lane", "l1")))).statusCode())
                    .isEqualTo(expected);
            assertThat(other.delete("/api/v1/books/" + bookId + "/storyboard/edit").statusCode()).isEqualTo(expected);
        }
    }

    @Test
    void cancelsRunningGeneration() throws Exception {
        var client = bootstrap("canceller");
        configureModel(client);
        String bookId = seededBook(client, "取消样本", 2, 2);
        delayMs = 2000;
        try {
            var started = json(client.post("/api/v1/books/" + bookId + "/storyboard/start", Map.of()));
            String taskId = started.get("id").asText();
            long deadline = System.currentTimeMillis() + 10_000;
            while (CALLS.get() == 0 && System.currentTimeMillis() < deadline) Thread.sleep(50);
            assertThat(CALLS.get()).isPositive();

            var cancelled = json(client.post("/api/v1/books/" + bookId + "/storyboard/" + taskId + "/cancel",
                    Map.of()));
            assertThat(cancelled.get("status").asText()).isEqualTo("cancelled");
            var view = awaitStatus(client, bookId, "cancelled");
            assertThat(view.get("board").isNull()).isTrue();
        } finally {
            delayMs = 0;
        }
    }

    private void configureModel(Client client) throws Exception {
        var saved = client.put("/api/v1/ai/settings", Map.of("baseUrl", MOCK_URL, "model", "deepseek-chat",
                "inputPrice", 2.0, "outputPrice", 8.0, "apiKey", API_KEY));
        assertThat(saved.statusCode()).isEqualTo(200);
        assertThat(saved.body()).doesNotContain(API_KEY);
    }

    private Client bootstrap(String username) throws Exception {
        var client = new Client();
        assertThat(client.post("/api/v1/auth/register", Map.of("username", username, "password", PASSWORD)).statusCode())
                .isEqualTo(201);
        return client;
    }

    private String seededBook(Client client, String title, int chapterCount, int analyzedCount) throws Exception {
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
            String content = chapterTitle + "\n" + "翠翠在河边等船。".repeat(8) + "\n";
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

    private Path workingPath(String bookId) {
        return DATA.resolve("private/texts/" + bookId + "/working.txt");
    }

    private String workingText(String bookId) throws IOException {
        return Files.readString(workingPath(bookId), StandardCharsets.UTF_8);
    }

    private JsonNode awaitStatus(Client client, String bookId, String expected) throws Exception {
        long deadline = System.currentTimeMillis() + 30_000;
        while (System.currentTimeMillis() < deadline) {
            JsonNode view = json(client.get("/api/v1/books/" + bookId + "/storyboard"));
            JsonNode task = view.get("task");
            if (task != null && task.has("status") && task.get("status").asText().equals(expected)) return view;
            Thread.sleep(100);
        }
        throw new AssertionError("任务未在限时内到达状态 " + expected);
    }

    private JsonNode json(HttpResponse<String> response) throws Exception {
        return MAPPER.readTree(response.body()).path("data");
    }

    private JsonNode error(HttpResponse<String> response) throws Exception {
        return MAPPER.readTree(response.body());
    }

    private static HttpServer startMockServer() {
        try {
            HttpServer server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
            server.setExecutor(Executors.newCachedThreadPool());
            server.createContext("/chat/completions", exchange -> {
                String body = new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8);
                CALLS.incrementAndGet();
                if (delayMs > 0) {
                    try {
                        Thread.sleep(delayMs);
                    } catch (InterruptedException exception) {
                        Thread.currentThread().interrupt();
                    }
                }
                String content;
                try {
                    var request = MAPPER.readTree(body);
                    String system = request.path("messages").path(0).path("content").asText();
                    String user = request.path("messages").path(1).path("content").asText();
                    if (system.contains("continuesPrevious")) content = sceneReply(user);
                    else if (system.contains("剧情线")) content = threadReply(user);
                    else content = "{}";
                } catch (Exception exception) {
                    exchange.sendResponseHeaders(500, 0);
                    exchange.close();
                    return;
                }
                var root = MAPPER.createObjectNode();
                root.putArray("choices").addObject().putObject("message").put("content", content);
                root.putObject("usage").put("prompt_tokens", 1000).put("completion_tokens", 800);
                byte[] bytes = MAPPER.writeValueAsBytes(root);
                exchange.getResponseHeaders().set("Content-Type", "application/json");
                exchange.sendResponseHeaders(200, bytes.length);
                exchange.getResponseBody().write(bytes);
                exchange.close();
            });
            server.start();
            return server;
        } catch (IOException exception) {
            throw new ExceptionInInitializerError(exception);
        }
    }

    private static String sceneReply(String user) throws Exception {
        List<Integer> positions = new java.util.ArrayList<>();
        var matcher = java.util.regex.Pattern.compile("【第(\\d+)章】").matcher(user);
        while (matcher.find()) positions.add(Integer.parseInt(matcher.group(1)));
        boolean continuesPrevious = user.contains("上一段最后一个场景");
        var root = MAPPER.createObjectNode();
        var scenes = root.putArray("scenes");
        for (int index = 0; index < positions.size(); index += 2) {
            int from = positions.get(index);
            int to = index + 1 < positions.size() ? positions.get(index + 1) : from;
            var scene = scenes.addObject();
            scene.put("title", "场景" + (index / 2 + 1));
            scene.put("summary", "第" + from + "章目标确立，第" + to + "章冲突升级。");
            scene.put("fromChapter", from);
            scene.put("toChapter", to);
            scene.put("conflict", "主角目标与外部阻力正面碰撞");
            scene.putObject("emotion").put("from", "平静").put("to", "紧张").put("trigger", "冲突升级");
            scene.put("continuesPrevious", continuesPrevious && index == 0);
        }
        return MAPPER.writeValueAsString(root);
    }

    private static String threadReply(String user) throws Exception {
        int count = 0;
        var matcher = java.util.regex.Pattern.compile("S\\d+（").matcher(user);
        while (matcher.find()) count++;
        String[] pool = {"主线", "暗线", "次线"};
        var root = MAPPER.createObjectNode();
        var threads = root.putArray("threads");
        for (int index = 0; index < count; index++) threads.add(pool[index % pool.length]);
        return MAPPER.writeValueAsString(root);
    }

    private static Path temporaryDirectory() {
        try {
            return Files.createTempDirectory("cliff-storyboard-test-");
        } catch (IOException exception) {
            throw new ExceptionInInitializerError(exception);
        }
    }

    private class Client {
        final CookieManager cookies = new CookieManager(null, CookiePolicy.ACCEPT_ALL);
        final HttpClient http = HttpClient.newBuilder()
                .cookieHandler(cookies).connectTimeout(Duration.ofSeconds(10)).build();

        HttpResponse<String> get(String path) throws Exception {
            return http.send(HttpRequest.newBuilder(uri(path)).timeout(Duration.ofSeconds(30)).GET().build(),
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
