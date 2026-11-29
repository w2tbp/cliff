package com.cliff.analysis;

import com.cliff.analysis.application.AnalysisService;
import com.cliff.ai.domain.ModelEndpointGuard;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.sun.net.httpserver.HttpServer;
import java.io.ByteArrayOutputStream;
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
import java.util.concurrent.CountDownLatch;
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
import static org.assertj.core.api.Assertions.within;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT,
        properties = "cliff.auth-attempts-per-window=1000")
@ActiveProfiles("dev")
class AnalysisIntegrationTest {
    static final String PASSWORD = "local-test-password-2026";
    static final String API_KEY = "sk-cliff-test-secret-2026";
    static final Path DATA = temporaryDirectory();
    static final ObjectMapper MAPPER = new ObjectMapper();
    static final HttpServer MOCK = startMockServer();
    static final String MOCK_URL = "http://127.0.0.1:" + MOCK.getAddress().getPort();
    static final AtomicInteger CALLS = new AtomicInteger();
    static volatile String lastAuthorization;
    static volatile Behavior behavior = body -> ok(validAnalysis());

    static final String VALID_ANALYSIS = """
            {"summary":"翠翠在河边等船，故事缓缓铺开。","function":"推进","viewpoint":"第三人称",\
            "events":[{"content":"翠翠在河边等船","claimType":"fact","quote":"翠翠在河边等船。"},\
            {"content":"气氛安宁","claimType":"inference","quote":"这句话并不在原文之中。"}],\
            "characters":[{"name":"翠翠","note":"在河边等船","quote":"翠翠在河边等船。"}],\
            "conflict":null,\
            "emotion":{"from":"平静","to":"期待","trigger":"等船","quote":"翠翠在河边等船。"},\
            "hook":{"content":"船会不会来","strength":3,"quote":"翠翠在河边等船。"}}""";

    @LocalServerPort int port;
    @Autowired JdbcTemplate jdbc;
    @Autowired PasswordEncoder passwords;
    @Autowired AnalysisService analysisService;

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
        for (String table : new String[] {"chapter_analyses", "analysis_tasks", "analysis_cache", "model_settings",
                "chapters", "sources", "books", "accounts", "SPRING_SESSION_ATTRIBUTES", "SPRING_SESSION"}) {
            jdbc.update("DELETE FROM " + table);
        }
        CALLS.set(0);
        behavior = body -> ok(validAnalysis());
    }

    @Test
    void settingsLifecycleKeepsKeySecret() throws Exception {
        var client = bootstrap("modeler");
        var defaults = json(client.get("/api/v1/ai/settings"));
        assertThat(defaults.get("baseUrl").asText()).isEqualTo("https://api.deepseek.com");
        assertThat(defaults.get("hasKey").asBoolean()).isFalse();
        assertThat(client.post("/api/v1/ai/test", Map.of()).statusCode()).isEqualTo(400);

        var saved = client.put("/api/v1/ai/settings", Map.of("baseUrl", MOCK_URL, "model", "deepseek-chat",
                "inputPrice", 2.0, "outputPrice", 8.0, "apiKey", API_KEY));
        assertThat(saved.statusCode()).isEqualTo(200);
        assertThat(saved.body()).doesNotContain(API_KEY);
        assertThat(json(saved).get("hasKey").asBoolean()).isTrue();

        var kept = client.put("/api/v1/ai/settings", Map.of("baseUrl", MOCK_URL, "model", "deepseek-chat",
                "inputPrice", 2.0, "outputPrice", 8.0));
        assertThat(json(kept).get("hasKey").asBoolean()).isTrue();

        byte[] cipher = jdbc.queryForObject("SELECT key_cipher FROM model_settings", byte[].class);
        assertThat(new String(cipher, StandardCharsets.ISO_8859_1)).doesNotContain(API_KEY);

        var tested = client.post("/api/v1/ai/test", Map.of());
        assertThat(tested.statusCode()).isEqualTo(200);
        assertThat(json(tested).get("ok").asBoolean()).isTrue();
        assertThat(lastAuthorization).isEqualTo("Bearer " + API_KEY);

        var view = client.get("/api/v1/ai/settings");
        assertThat(view.body()).doesNotContain(API_KEY).doesNotContain("apiKey");
        var cleared = client.delete("/api/v1/ai/key");
        assertThat(json(cleared).get("hasKey").asBoolean()).isFalse();
        assertThat(client.put("/api/v1/ai/settings", Map.of("baseUrl", "not a url", "model", "m",
                "inputPrice", 2.0, "outputPrice", 8.0)).statusCode()).isEqualTo(400);
    }

    @Test
    void estimateStartCompleteEvidenceAndCache() throws Exception {
        var client = bootstrap("analyst");
        String bookId = bookWithChapters(client, "flow");
        var estimate = json(client.post("/api/v1/books/" + bookId + "/analysis/estimate", Map.of()));
        assertThat(estimate.get("chapters").asInt()).isEqualTo(4);
        assertThat(estimate.get("cost").asDouble()).isGreaterThan(0);
        assertThat(client.post("/api/v1/books/" + bookId + "/analysis/start", Map.of()).statusCode()).isEqualTo(400);
        saveSettings(client);

        String chapterId = json(client.get("/api/v1/books/" + bookId + "/chapters")).get(1).get("id").asText();
        var missing = client.get("/api/v1/books/" + bookId + "/analysis/chapters/" + chapterId);
        assertThat(missing.statusCode()).isEqualTo(404);
        assertThat(error(missing).get("errorCode").asText()).isEqualTo("ANALYSIS_NOT_FOUND");

        var started = json(client.post("/api/v1/books/" + bookId + "/analysis/start", Map.of()));
        assertThat(started.get("status").asText()).isEqualTo("running");
        var task = awaitStatus(client, bookId, "completed");
        assertThat(task.get("doneChapters").asInt()).isEqualTo(4);
        assertThat(task.get("failedChapters").asInt()).isZero();
        assertThat(task.get("inputTokens").asInt()).isEqualTo(4000);
        assertThat(task.get("outputTokens").asInt()).isEqualTo(3200);
        assertThat(task.get("cost").asDouble()).isCloseTo(0.0336, within(1e-6));
        assertThat(CALLS.get()).isEqualTo(4);

        String content = json(client.get("/api/v1/books/" + bookId + "/chapters/" + chapterId + "/content"))
                .get("content").asText();
        var result = json(client.get("/api/v1/books/" + bookId + "/analysis/chapters/" + chapterId)).get("result");
        var supported = result.get("events").get(0);
        int start = supported.get("evidence").get("start").asInt();
        int end = supported.get("evidence").get("end").asInt();
        assertThat(content.substring(start, end)).isEqualTo("翠翠在河边等船。");
        var unsupported = result.get("events").get(1);
        assertThat(unsupported.get("unsupported").asBoolean()).isTrue();
        assertThat(unsupported.has("evidence")).isFalse();
        assertThat(result.get("emotion").get("evidence")).isNotNull();

        var cachedTask = json(client.post("/api/v1/books/" + bookId + "/analysis/start", Map.of()));
        assertThat(cachedTask.get("id").asText()).isNotEqualTo(task.get("id").asText());
        var finished = awaitStatus(client, bookId, "completed");
        assertThat(finished.get("cost").asDouble()).isZero();
        assertThat(finished.get("inputTokens").asInt()).isZero();
        assertThat(CALLS.get()).isEqualTo(4);
        var rows = json(client.get("/api/v1/books/" + bookId + "/analysis")).get("chapters");
        rows.forEach(row -> assertThat(row.get("cached").asBoolean()).isTrue());
    }

    @Test
    void budgetStopsTaskAndNewTaskResumesWithCache() throws Exception {
        var client = bootstrap("budgeter");
        String bookId = bookWithChapters(client, "budget");
        saveSettings(client);
        assertThat(client.post("/api/v1/books/" + bookId + "/analysis/start", Map.of("budget", 0)).statusCode())
                .isEqualTo(400);
        var started = json(client.post("/api/v1/books/" + bookId + "/analysis/start", Map.of("budget", 0.049)));
        var task = awaitStatus(client, bookId, "budget_stopped");
        assertThat(task.get("doneChapters").asInt()).isEqualTo(1);
        assertThat(task.get("error").asText()).contains("预算");
        String taskId = started.get("id").asText();
        var rejected = client.post("/api/v1/books/" + bookId + "/analysis/" + taskId + "/retry", Map.of());
        assertThat(rejected.statusCode()).isEqualTo(400);
        assertThat(error(rejected).get("errorCode").asText()).isEqualTo("INVALID_STATE");

        client.post("/api/v1/books/" + bookId + "/analysis/start", Map.of());
        var finished = awaitStatus(client, bookId, "completed");
        assertThat(finished.get("doneChapters").asInt()).isEqualTo(4);
        assertThat(finished.get("cost").asDouble()).isCloseTo(0.0252, within(1e-6));
        var rows = json(client.get("/api/v1/books/" + bookId + "/analysis")).get("chapters");
        assertThat(rows.get(0).get("cached").asBoolean()).isTrue();
        assertThat(rows.get(1).get("cached").asBoolean()).isFalse();
    }

    @Test
    void repairLoopFixesInvalidOutputAndRetryRecoversFailedChapter() throws Exception {
        var client = bootstrap("repairer");
        String bookId = bookWithChapters(client, "repair");
        saveSettings(client);
        AtomicInteger firstChapterCalls = new AtomicInteger();
        behavior = body -> {
            if (body.contains("第一章") && firstChapterCalls.incrementAndGet() == 1) return ok("这不是 JSON");
            return ok(validAnalysis());
        };
        client.post("/api/v1/books/" + bookId + "/analysis/start", Map.of());
        var task = awaitStatus(client, bookId, "completed");
        assertThat(task.get("doneChapters").asInt()).isEqualTo(4);
        assertThat(CALLS.get()).isEqualTo(5);
        var rows = json(client.get("/api/v1/books/" + bookId + "/analysis")).get("chapters");
        assertThat(rows.get(1).get("outputTokens").asInt()).isEqualTo(1600);

        String secondBook = bookWithChapters(client, "retry");
        behavior = body -> body.contains("第二章") || body.contains("永远不是 JSON")
                ? ok("永远不是 JSON") : ok(validAnalysis());
        var started = json(client.post("/api/v1/books/" + secondBook + "/analysis/start", Map.of()));
        var failed = awaitStatus(client, secondBook, "partial_failed");
        assertThat(failed.get("failedChapters").asInt()).isEqualTo(1);
        assertThat(failed.get("doneChapters").asInt()).isEqualTo(3);
        var failedRows = json(client.get("/api/v1/books/" + secondBook + "/analysis")).get("chapters");
        assertThat(failedRows.get(2).get("status").asText()).isEqualTo("failed");
        assertThat(failedRows.get(2).get("error").asText()).contains("结构化校验失败");

        behavior = body -> ok(validAnalysis());
        String taskId = started.get("id").asText();
        var retried = client.post("/api/v1/books/" + secondBook + "/analysis/" + taskId + "/retry", Map.of());
        assertThat(retried.statusCode()).isEqualTo(200);
        var recovered = awaitStatus(client, secondBook, "completed");
        assertThat(recovered.get("doneChapters").asInt()).isEqualTo(4);
        assertThat(recovered.get("failedChapters").asInt()).isZero();
    }

    @Test
    void authFailureAbortsWholeTaskUntilRetry() throws Exception {
        var client = bootstrap("aborted");
        String bookId = bookWithChapters(client, "auth");
        saveSettings(client);
        behavior = body -> new MockReply(401, "{\"error\":\"invalid key\"}");
        var started = json(client.post("/api/v1/books/" + bookId + "/analysis/start", Map.of()));
        var task = awaitStatus(client, bookId, "partial_failed");
        assertThat(task.get("doneChapters").asInt()).isZero();
        assertThat(task.get("failedChapters").asInt()).isEqualTo(1);
        assertThat(task.get("error").asText()).contains("Key 无效");
        assertThat(CALLS.get()).isEqualTo(1);
        var rows = json(client.get("/api/v1/books/" + bookId + "/analysis")).get("chapters");
        assertThat(rows.get(1).get("status").asText()).isEqualTo("pending");

        behavior = body -> ok(validAnalysis());
        client.post("/api/v1/books/" + bookId + "/analysis/" + started.get("id").asText() + "/retry", Map.of());
        var recovered = awaitStatus(client, bookId, "completed");
        assertThat(recovered.get("doneChapters").asInt()).isEqualTo(4);
    }

    @Test
    void startIsIdempotentAndCancelKeepsFinishedResults() throws Exception {
        var client = bootstrap("canceller");
        String bookId = bookWithChapters(client, "cancel");
        saveSettings(client);
        CountDownLatch gate = new CountDownLatch(1);
        behavior = body -> {
            gate.await();
            return ok(validAnalysis());
        };
        var started = json(client.post("/api/v1/books/" + bookId + "/analysis/start", Map.of()));
        String taskId = started.get("id").asText();
        var again = json(client.post("/api/v1/books/" + bookId + "/analysis/start", Map.of()));
        assertThat(again.get("id").asText()).isEqualTo(taskId);

        var cancelled = json(client.post("/api/v1/books/" + bookId + "/analysis/" + taskId + "/cancel", Map.of()));
        assertThat(cancelled.get("status").asText()).isEqualTo("cancelled");
        gate.countDown();
        long deadline = System.currentTimeMillis() + 15_000;
        HttpResponse<String> retried;
        while (true) {
            retried = client.post("/api/v1/books/" + bookId + "/analysis/" + taskId + "/retry", Map.of());
            if (retried.statusCode() == 200) break;
            assertThat(error(retried).get("errorCode").asText()).isEqualTo("TASK_RUNNING");
            if (System.currentTimeMillis() > deadline) throw new AssertionError("任务未能停止");
            Thread.sleep(100);
        }
        var recovered = awaitStatus(client, bookId, "completed");
        assertThat(recovered.get("doneChapters").asInt()).isEqualTo(4);
    }

    @Test
    void modelSplitSuggestionValidatesQuotesAndApplies() throws Exception {
        var client = bootstrap("splitter");
        String bookId = json(client.post("/api/v1/books", Map.of("title", "兜底", "author", "")))
                .get("id").asText();
        String text = "开场白\n夜色渐深，河水安静。\n壹 起风\n" + "翠翠在河边等船。".repeat(12)
                + "\n贰 落雨\n" + "爷爷摆渡去了。".repeat(12) + "\n";
        client.upload(bookId, "plain.txt", text.getBytes(StandardCharsets.UTF_8), null, false, true);
        saveSettings(client);
        behavior = body -> ok("""
                {"chapters":[{"title":"起风","quote":"壹 起风"},{"title":"落雨","quote":"贰 落雨"},\
                {"title":"虚构","quote":"原文没有这一行"}]}""");
        var suggestion = json(client.post("/api/v1/books/" + bookId + "/split/suggest", Map.of()));
        var proposals = suggestion.get("proposals");
        assertThat(proposals).hasSize(3);
        assertThat(proposals.get(0).get("title").asText()).isEqualTo("开篇");
        assertThat(proposals.get(1).get("start").asInt()).isEqualTo(text.indexOf("壹 起风"));
        assertThat(proposals.get(2).get("start").asInt()).isEqualTo(text.indexOf("贰 落雨"));
        assertThat(suggestion.get("cost").asDouble()).isGreaterThan(0);

        var applied = json(client.post("/api/v1/books/" + bookId + "/split/apply",
                Map.of("boundaries", List.of(Map.of("title", "起风", "start", text.indexOf("壹 起风")),
                        Map.of("title", "落雨", "start", text.indexOf("贰 落雨"))))));
        assertThat(applied).hasSize(3);
        applied.forEach(chapter -> assertThat(chapter.get("confidence").asText()).isEqualTo("model"));
        assertThat(json(client.get("/api/v1/books/" + bookId + "/source")).get("split").asBoolean()).isTrue();
        assertThat(client.post("/api/v1/books/" + bookId + "/split/apply",
                Map.of("boundaries", List.of(Map.of("title", "非法", "start", 1)))).statusCode()).isEqualTo(400);

        String confident = json(client.post("/api/v1/books", Map.of("title", "规则", "author", "")))
                .get("id").asText();
        client.upload(confident, "s.txt", sampleText("confident").getBytes(StandardCharsets.UTF_8), null, false, true);
        var rejected = client.post("/api/v1/books/" + confident + "/split/suggest", Map.of());
        assertThat(rejected.statusCode()).isEqualTo(400);
        assertThat(error(rejected).get("errorCode").asText()).isEqualTo("SPLIT_CONFIDENT");

        String longBook = json(client.post("/api/v1/books", Map.of("title", "超长", "author", "")))
                .get("id").asText();
        client.upload(longBook, "long.txt", "无标题段落文字。\n".repeat(3000).getBytes(StandardCharsets.UTF_8),
                null, false, true);
        var tooLong = client.post("/api/v1/books/" + longBook + "/split/suggest", Map.of());
        assertThat(tooLong.statusCode()).isEqualTo(400);
        assertThat(error(tooLong).get("errorCode").asText()).isEqualTo("TEXT_TOO_LONG");
    }

    @Test
    void analysisEndpointsEnforceOwnershipAndRecoverInterrupted() throws Exception {
        var owner = bootstrap("owner");
        String bookId = bookWithChapters(owner, "private");
        saveSettings(owner);
        owner.post("/api/v1/books/" + bookId + "/analysis/start", Map.of());
        awaitStatus(owner, bookId, "completed");
        String taskId = json(owner.get("/api/v1/books/" + bookId + "/analysis")).get("task").get("id").asText();
        String chapterId = json(owner.get("/api/v1/books/" + bookId + "/chapters")).get(1).get("id").asText();

        jdbc.update("INSERT INTO accounts(id, username, password_hash, created_at) VALUES (?, ?, ?, ?)",
                UUID.randomUUID().toString(), "stranger", passwords.encode(PASSWORD), Instant.now().toString());
        var stranger = new Client();
        stranger.post("/api/v1/auth/login", Map.of("username", "stranger", "password", PASSWORD));
        assertThat(stranger.get("/api/v1/books/" + bookId + "/analysis").statusCode()).isEqualTo(403);
        assertThat(stranger.post("/api/v1/books/" + bookId + "/analysis/start", Map.of()).statusCode()).isEqualTo(403);
        assertThat(stranger.get("/api/v1/books/" + bookId + "/analysis/chapters/" + chapterId).statusCode())
                .isEqualTo(403);
        assertThat(stranger.post("/api/v1/books/" + bookId + "/analysis/" + taskId + "/cancel", Map.of()).statusCode())
                .isEqualTo(403);
        assertThat(json(stranger.get("/api/v1/ai/settings")).get("hasKey").asBoolean()).isFalse();

        String ownerId = jdbc.queryForObject("SELECT owner_id FROM books WHERE id = ?", String.class, bookId);
        String fakeTask = UUID.randomUUID().toString();
        String now = Instant.now().toString();
        jdbc.update("INSERT INTO analysis_tasks(id, book_id, owner_id, status, model, prompt_version, "
                        + "estimate, total_chapters, created_at, updated_at) VALUES (?, ?, ?, 'running', 'm', 'v', 0, 1, ?, ?)",
                fakeTask, bookId, ownerId, now, now);
        analysisService.recoverInterrupted();
        assertThat(jdbc.queryForObject("SELECT status FROM analysis_tasks WHERE id = ?", String.class, fakeTask))
                .isEqualTo("interrupted");
    }

    private Client bootstrap(String username) throws Exception {
        var client = new Client();
        assertThat(client.post("/api/v1/auth/register", Map.of("username", username, "password", PASSWORD)).statusCode())
                .isEqualTo(201);
        return client;
    }

    private void saveSettings(Client client) throws Exception {
        assertThat(client.put("/api/v1/ai/settings", Map.of("baseUrl", MOCK_URL, "model", "deepseek-chat",
                "inputPrice", 2.0, "outputPrice", 8.0, "apiKey", API_KEY)).statusCode()).isEqualTo(200);
    }

    private String bookWithChapters(Client client, String marker) throws Exception {
        String bookId = json(client.post("/api/v1/books", Map.of("title", "分析-" + marker, "author", "")))
                .get("id").asText();
        assertThat(client.upload(bookId, "s.txt", sampleText(marker).getBytes(StandardCharsets.UTF_8),
                null, false, true).statusCode()).isEqualTo(200);
        assertThat(json(client.post("/api/v1/books/" + bookId + "/split", Map.of())).get("count").asInt()).isEqualTo(4);
        return bookId;
    }

    private JsonNode awaitStatus(Client client, String bookId, String expected) throws Exception {
        long deadline = System.currentTimeMillis() + 30_000;
        while (System.currentTimeMillis() < deadline) {
            JsonNode task = json(client.get("/api/v1/books/" + bookId + "/analysis")).get("task");
            if (task.has("status") && task.get("status").asText().equals(expected)) return task;
            Thread.sleep(100);
        }
        throw new AssertionError("任务未在限时内到达状态 " + expected);
    }

    static String sampleText(String marker) {
        StringBuilder text = new StringBuilder("测试小说\n作者：测试\n");
        for (String title : new String[] {"第一章 初见", "第二章 重逢", "第三章 告别"}) {
            text.append(title).append('\n');
            text.append("翠翠在河边等船。".repeat(15)).append('\n');
            text.append("书签：").append(marker).append('\n');
        }
        return text.toString();
    }

    static String validAnalysis() {
        return VALID_ANALYSIS;
    }

    static MockReply ok(String content) throws IOException {
        var root = MAPPER.createObjectNode();
        root.putArray("choices").addObject().putObject("message").put("content", content);
        root.putObject("usage").put("prompt_tokens", 1000).put("completion_tokens", 800);
        return new MockReply(200, MAPPER.writeValueAsString(root));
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
                lastAuthorization = exchange.getRequestHeaders().getFirst("Authorization");
                MockReply reply;
                try {
                    reply = behavior.reply(body);
                } catch (Exception exception) {
                    reply = new MockReply(500, "{\"error\":\"mock failure\"}");
                }
                byte[] bytes = reply.body().getBytes(StandardCharsets.UTF_8);
                exchange.getResponseHeaders().set("Content-Type", "application/json");
                exchange.sendResponseHeaders(reply.status(), bytes.length);
                exchange.getResponseBody().write(bytes);
                exchange.close();
            });
            server.start();
            return server;
        } catch (IOException exception) {
            throw new ExceptionInInitializerError(exception);
        }
    }

    private static Path temporaryDirectory() {
        try {
            return Files.createTempDirectory("cliff-analysis-test-");
        } catch (IOException exception) {
            throw new ExceptionInInitializerError(exception);
        }
    }

    interface Behavior {
        MockReply reply(String body) throws Exception;
    }

    record MockReply(int status, String body) { }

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

        HttpResponse<String> upload(String bookId, String filename, byte[] bytes, String encoding,
                                    boolean replace, boolean withCsrf) throws Exception {
            String boundary = "----cliff-test-boundary";
            var body = new ByteArrayOutputStream();
            if (encoding != null) {
                body.write(("--" + boundary + "\r\nContent-Disposition: form-data; name=\"encoding\"\r\n\r\n"
                        + encoding + "\r\n").getBytes(StandardCharsets.UTF_8));
            }
            if (replace) {
                body.write(("--" + boundary + "\r\nContent-Disposition: form-data; name=\"replace\"\r\n\r\ntrue\r\n")
                        .getBytes(StandardCharsets.UTF_8));
            }
            body.write(("--" + boundary + "\r\nContent-Disposition: form-data; name=\"file\"; filename=\""
                    + filename + "\"\r\nContent-Type: application/octet-stream\r\n\r\n")
                    .getBytes(StandardCharsets.UTF_8));
            body.write(bytes);
            body.write(("\r\n--" + boundary + "--\r\n").getBytes(StandardCharsets.UTF_8));
            var builder = HttpRequest.newBuilder(uri("/api/v1/books/" + bookId + "/import"))
                    .timeout(Duration.ofSeconds(60))
                    .header("Content-Type", "multipart/form-data; boundary=" + boundary);
            if (withCsrf) builder.header("X-CSRF-TOKEN", csrf());
            return send(builder.POST(HttpRequest.BodyPublishers.ofByteArray(body.toByteArray())).build());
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