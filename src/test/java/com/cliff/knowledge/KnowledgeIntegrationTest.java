package com.cliff.knowledge;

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
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.Executors;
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
class KnowledgeIntegrationTest {
    static final String PASSWORD = "local-test-password-2026";
    static final String API_KEY = "sk-cliff-test-secret-2026";
    static final Path DATA = temporaryDirectory();
    static final ObjectMapper MAPPER = new ObjectMapper();
    static final HttpServer MOCK = startMockServer();
    static final String MOCK_URL = "http://127.0.0.1:" + MOCK.getAddress().getPort();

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
        for (String table : new String[] {"chapter_analysis_edits", "knowledge_characters", "knowledge_foreshadows",
                "chapter_analyses", "analysis_tasks", "analysis_cache", "model_settings",
                "chapters", "sources", "books", "accounts", "SPRING_SESSION_ATTRIBUTES", "SPRING_SESSION"}) {
            jdbc.update("DELETE FROM " + table);
        }
    }

    @Test
    void charactersAggregateConfirmMergeAndKeepTombstone() throws Exception {
        var client = bootstrap("keeper");
        String bookId = analyzedBook(client, "people");
        var cards = json(client.get("/api/v1/books/" + bookId + "/knowledge/characters"));
        assertThat(cards).hasSize(1);
        var card = cards.get(0);
        assertThat(card.get("name").asText()).isEqualTo("翠翠");
        assertThat(card.get("userConfirmed").asBoolean()).isFalse();
        assertThat(card.get("appearances")).hasSize(4);
        assertThat(card.get("stale").asBoolean()).isFalse();
        JsonNode appearance = card.get("appearances").get(1);
        String chapterId = appearance.get("chapterId").asText();
        String content = json(client.get("/api/v1/books/" + bookId + "/chapters/" + chapterId + "/content"))
                .get("content").asText();
        JsonNode evidence = appearance.get("evidence");
        assertThat(content.substring(evidence.get("start").asInt(), evidence.get("end").asInt()))
                .isEqualTo("翠翠在河边等船。");

        String cardId = card.get("id").asText();
        var confirmed = json(client.patch("/api/v1/books/" + bookId + "/knowledge/characters/" + cardId,
                Map.of("identity", "渡船少女", "userConfirmed", true)));
        assertThat(confirmed.get("identity").asText()).isEqualTo("渡船少女");
        assertThat(confirmed.get("userConfirmed").asBoolean()).isTrue();

        var created = client.post("/api/v1/books/" + bookId + "/knowledge/characters",
                Map.of("name", "爷爷", "aliases", java.util.List.of("老船夫"), "identity", "摆渡人"));
        assertThat(created.statusCode()).isEqualTo(201);
        assertThat(json(created).get("userConfirmed").asBoolean()).isTrue();
        assertThat(client.post("/api/v1/books/" + bookId + "/knowledge/characters",
                Map.of("name", "爷爷")).statusCode()).isEqualTo(409);

        var alias = json(client.post("/api/v1/books/" + bookId + "/knowledge/characters",
                Map.of("name", "翠翠儿", "aliases", java.util.List.of())));
        var merged = json(client.post("/api/v1/books/" + bookId + "/knowledge/characters/"
                + alias.get("id").asText() + "/merge", Map.of("targetId", cardId)));
        assertThat(merged.get("aliases")).hasSize(1);
        assertThat(merged.get("aliases").get(0).asText()).isEqualTo("翠翠儿");
        var afterMerge = json(client.get("/api/v1/books/" + bookId + "/knowledge/characters"));
        assertThat(afterMerge).hasSize(2);
        assertThat(client.post("/api/v1/books/" + bookId + "/knowledge/characters/" + cardId + "/merge",
                Map.of("targetId", cardId)).statusCode()).isEqualTo(400);

        assertThat(client.delete("/api/v1/books/" + bookId + "/knowledge/characters/" + cardId).statusCode())
                .isEqualTo(204);
        var afterDelete = json(client.get("/api/v1/books/" + bookId + "/knowledge/characters"));
        assertThat(afterDelete).hasSize(1);
        assertThat(afterDelete.get(0).get("name").asText()).isEqualTo("爷爷");
        assertThat(jdbc.queryForObject("SELECT status FROM knowledge_characters WHERE id = ?", String.class, cardId))
                .isEqualTo("deleted");
        var revived = json(client.post("/api/v1/books/" + bookId + "/knowledge/characters", Map.of("name", "翠翠")));
        assertThat(revived.get("id").asText()).isEqualTo(cardId);
        assertThat(revived.get("userConfirmed").asBoolean()).isTrue();
    }

    @Test
    void foreshadowsSyncDecideEditAndManualAdd() throws Exception {
        var client = bootstrap("shadow");
        String bookId = analyzedBook(client, "foreshadow");
        var list = json(client.get("/api/v1/books/" + bookId + "/knowledge/foreshadows"));
        assertThat(list).hasSize(4);
        list.forEach(item -> {
            assertThat(item.get("status").asText()).isEqualTo("suspected");
            assertThat(item.get("origin").asText()).isEqualTo("model");
            assertThat(item.get("stale").asBoolean()).isFalse();
        });
        String firstId = list.get(1).get("id").asText();
        String chapterId = list.get(1).get("chapterId").asText();
        String content = json(client.get("/api/v1/books/" + bookId + "/chapters/" + chapterId + "/content"))
                .get("content").asText();
        JsonNode evidence = list.get(1).get("evidence");
        assertThat(content.substring(evidence.get("start").asInt(), evidence.get("end").asInt()))
                .isEqualTo("翠翠在河边等船。");
        assertThat(list.get(0).get("unsupported").asBoolean()).isTrue();

        assertThat(json(client.post("/api/v1/books/" + bookId + "/knowledge/foreshadows/" + firstId + "/decide",
                Map.of("decision", "confirmed"))).get("status").asText()).isEqualTo("confirmed");
        assertThat(json(client.post("/api/v1/books/" + bookId + "/knowledge/foreshadows/"
                + list.get(2).get("id").asText() + "/decide",
                Map.of("decision", "rejected"))).get("status").asText()).isEqualTo("rejected");
        assertThat(client.post("/api/v1/books/" + bookId + "/knowledge/foreshadows/" + firstId + "/decide",
                Map.of("decision", "maybe")).statusCode()).isEqualTo(400);
        var again = json(client.get("/api/v1/books/" + bookId + "/knowledge/foreshadows"));
        assertThat(again).hasSize(4);
        assertThat(again.get(1).get("status").asText()).isEqualTo("confirmed");
        assertThat(again.get(2).get("status").asText()).isEqualTo("rejected");

        var manual = client.post("/api/v1/books/" + bookId + "/knowledge/foreshadows",
                Map.of("content", "白塔的来历", "chapterId", chapterId, "quote", "翠翠在河边等船。", "strength", 4));
        assertThat(manual.statusCode()).isEqualTo(201);
        JsonNode manualNode = json(manual);
        assertThat(manualNode.get("origin").asText()).isEqualTo("user");
        assertThat(manualNode.get("status").asText()).isEqualTo("confirmed");
        assertThat(manualNode.has("evidence")).isTrue();
        String otherChapter = json(client.get("/api/v1/books/" + bookId + "/chapters")).get(2).get("id").asText();
        var edited = json(client.patch("/api/v1/books/" + bookId + "/knowledge/foreshadows/"
                + manualNode.get("id").asText(),
                Map.of("chapterId", otherChapter, "quote", "这句话并不在原文之中。")));
        assertThat(edited.get("unsupported").asBoolean()).isTrue();
        assertThat(edited.get("evidence").isNull()).isTrue();
        assertThat(edited.get("stale").asBoolean()).isFalse();
        assertThat(client.patch("/api/v1/books/" + bookId + "/knowledge/foreshadows/" + manualNode.get("id").asText(),
                Map.of("chapterId", UUID.randomUUID().toString())).statusCode()).isEqualTo(400);
        assertThat(client.delete("/api/v1/books/" + bookId + "/knowledge/foreshadows/"
                + manualNode.get("id").asText()).statusCode()).isEqualTo(204);
        assertThat(json(client.get("/api/v1/books/" + bookId + "/knowledge/foreshadows"))).hasSize(4);
    }

    @Test
    void editOverridesAiKeepsOriginalAndRevalidatesQuotes() throws Exception {
        var client = bootstrap("editor");
        String bookId = analyzedBook(client, "edit");
        String chapterId = json(client.get("/api/v1/books/" + bookId + "/chapters")).get(1).get("id").asText();
        String path = "/api/v1/books/" + bookId + "/analysis/chapters/" + chapterId;
        var original = json(client.get(path));
        assertThat(original.get("source").asText()).isEqualTo("ai");
        assertThat(original.get("stale").asBoolean()).isFalse();
        assertThat(original.get("aiResult").isNull()).isTrue();

        JsonNode edited = MAPPER.readTree(VALID_ANALYSIS);
        ((com.fasterxml.jackson.databind.node.ObjectNode) edited).put("summary", "用户改写的摘要。");
        ((com.fasterxml.jackson.databind.node.ObjectNode) edited.get("events").get(0))
                .put("quote", "这句话并不在原文之中。");
        var saved = client.put(path + "/edit", Map.of("result", edited));
        assertThat(saved.statusCode()).isEqualTo(200);
        JsonNode view = json(saved);
        assertThat(view.get("source").asText()).isEqualTo("user");
        assertThat(view.get("result").get("summary").asText()).isEqualTo("用户改写的摘要。");
        assertThat(view.get("result").get("events").get(0).get("unsupported").asBoolean()).isTrue();
        assertThat(view.get("aiResult").get("summary").asText()).isEqualTo("翠翠在河边等船，故事缓缓铺开。");
        assertThat(view.get("editedAt").asText()).isNotEmpty();
        assertThat(view.get("stale").asBoolean()).isFalse();

        ((com.fasterxml.jackson.databind.node.ObjectNode) edited).put("function", "不存在的功能");
        assertThat(client.put(path + "/edit", Map.of("result", edited)).statusCode()).isEqualTo(400);
        assertThat(client.put(path + "/edit", Map.of()).statusCode()).isEqualTo(400);

        assertThat(client.delete(path + "/edit").statusCode()).isEqualTo(204);
        var reverted = json(client.get(path));
        assertThat(reverted.get("source").asText()).isEqualTo("ai");
        assertThat(reverted.get("result").get("summary").asText()).isEqualTo("翠翠在河边等船，故事缓缓铺开。");
    }

    @Test
    void textChangeMarksStaleAndRerunOrReeditClearsIt() throws Exception {
        var client = bootstrap("stale");
        String bookId = analyzedBook(client, "stale");
        var chapters = json(client.get("/api/v1/books/" + bookId + "/chapters"));
        String second = chapters.get(1).get("id").asText();
        String third = chapters.get(2).get("id").asText();
        JsonNode edited = MAPPER.readTree(VALID_ANALYSIS);
        ((com.fasterxml.jackson.databind.node.ObjectNode) edited).put("summary", "校正摘要。");
        client.put("/api/v1/books/" + bookId + "/analysis/chapters/" + second + "/edit", Map.of("result", edited));
        json(client.get("/api/v1/books/" + bookId + "/knowledge/foreshadows"));

        assertThat(client.post("/api/v1/books/" + bookId + "/chapters/" + third + "/split",
                Map.of("offset", 30)).statusCode()).isEqualTo(200);
        var staleView = json(client.get("/api/v1/books/" + bookId + "/analysis/chapters/" + third));
        assertThat(staleView.get("stale").asBoolean()).isTrue();
        var staleEdit = json(client.get("/api/v1/books/" + bookId + "/analysis/chapters/" + second));
        assertThat(staleEdit.get("source").asText()).isEqualTo("user");
        assertThat(staleEdit.get("stale").asBoolean()).isFalse();

        var shadows = json(client.get("/api/v1/books/" + bookId + "/knowledge/foreshadows"));
        assertThat(shadows).hasSize(4);
        long staleShadows = java.util.stream.StreamSupport.stream(shadows.spliterator(), false)
                .filter(item -> item.get("stale").asBoolean()).count();
        assertThat(staleShadows).isEqualTo(1);
        var cards = json(client.get("/api/v1/books/" + bookId + "/knowledge/characters"));
        assertThat(cards.get(0).get("stale").asBoolean()).isTrue();

        client.post("/api/v1/books/" + bookId + "/analysis/start", Map.of());
        awaitStatus(client, bookId, "completed");
        var refreshed = json(client.get("/api/v1/books/" + bookId + "/analysis/chapters/" + third));
        assertThat(refreshed.get("stale").asBoolean()).isFalse();
        var stillEdited = json(client.get("/api/v1/books/" + bookId + "/analysis/chapters/" + second));
        assertThat(stillEdited.get("source").asText()).isEqualTo("user");
        assertThat(stillEdited.get("stale").asBoolean()).isFalse();
        var shadowsAfter = json(client.get("/api/v1/books/" + bookId + "/knowledge/foreshadows"));
        assertThat(java.util.stream.StreamSupport.stream(shadowsAfter.spliterator(), false)
                .filter(item -> item.get("stale").asBoolean()).count()).isZero();
        var cardsAfter = json(client.get("/api/v1/books/" + bookId + "/knowledge/characters"));
        assertThat(cardsAfter.get(0).get("stale").asBoolean()).isFalse();

        assertThat(client.post("/api/v1/books/" + bookId + "/chapters/" + second + "/split",
                Map.of("offset", 20)).statusCode()).isEqualTo(200);
        var editStale = json(client.get("/api/v1/books/" + bookId + "/analysis/chapters/" + second));
        assertThat(editStale.get("stale").asBoolean()).isTrue();
        client.put("/api/v1/books/" + bookId + "/analysis/chapters/" + second + "/edit", Map.of("result", edited));
        assertThat(json(client.get("/api/v1/books/" + bookId + "/analysis/chapters/" + second))
                .get("stale").asBoolean()).isFalse();
    }

    @Test
    void knowledgeAndEditEndpointsEnforceOwnership() throws Exception {
        var owner = bootstrap("owner");
        String bookId = analyzedBook(owner, "private");
        String chapterId = json(owner.get("/api/v1/books/" + bookId + "/chapters")).get(1).get("id").asText();
        String cardId = json(owner.get("/api/v1/books/" + bookId + "/knowledge/characters")).get(0).get("id").asText();
        String shadowId = json(owner.get("/api/v1/books/" + bookId + "/knowledge/foreshadows")).get(0).get("id").asText();

        var anonymous = new Client();
        assertThat(anonymous.get("/api/v1/books/" + bookId + "/knowledge/characters").statusCode()).isEqualTo(401);
        assertThat(anonymous.get("/api/v1/books/" + bookId + "/analysis/chapters/" + chapterId).statusCode())
                .isEqualTo(401);

        jdbc.update("INSERT INTO accounts(id, username, password_hash, created_at) VALUES (?, ?, ?, ?)",
                UUID.randomUUID().toString(), "stranger", passwords.encode(PASSWORD), Instant.now().toString());
        var stranger = new Client();
        stranger.post("/api/v1/auth/login", Map.of("username", "stranger", "password", PASSWORD));
        assertThat(stranger.get("/api/v1/books/" + bookId + "/knowledge/characters").statusCode()).isEqualTo(403);
        assertThat(stranger.get("/api/v1/books/" + bookId + "/knowledge/foreshadows").statusCode()).isEqualTo(403);
        assertThat(stranger.post("/api/v1/books/" + bookId + "/knowledge/characters",
                Map.of("name", "冒名")).statusCode()).isEqualTo(403);
        assertThat(stranger.patch("/api/v1/books/" + bookId + "/knowledge/characters/" + cardId,
                Map.of("identity", "x")).statusCode()).isEqualTo(403);
        assertThat(stranger.post("/api/v1/books/" + bookId + "/knowledge/characters/" + cardId + "/merge",
                Map.of("targetId", cardId)).statusCode()).isEqualTo(403);
        assertThat(stranger.delete("/api/v1/books/" + bookId + "/knowledge/characters/" + cardId).statusCode())
                .isEqualTo(403);
        assertThat(stranger.post("/api/v1/books/" + bookId + "/knowledge/foreshadows/" + shadowId + "/decide",
                Map.of("decision", "confirmed")).statusCode()).isEqualTo(403);
        assertThat(stranger.delete("/api/v1/books/" + bookId + "/knowledge/foreshadows/" + shadowId).statusCode())
                .isEqualTo(403);
        assertThat(stranger.get("/api/v1/books/" + bookId + "/analysis/chapters/" + chapterId).statusCode())
                .isEqualTo(403);
        assertThat(stranger.put("/api/v1/books/" + bookId + "/analysis/chapters/" + chapterId + "/edit",
                Map.of("result", MAPPER.readTree(VALID_ANALYSIS))).statusCode()).isEqualTo(403);
        assertThat(stranger.delete("/api/v1/books/" + bookId + "/analysis/chapters/" + chapterId + "/edit").statusCode())
                .isEqualTo(403);
    }

    private Client bootstrap(String username) throws Exception {
        var client = new Client();
        assertThat(client.post("/api/v1/auth/register", Map.of("username", username, "password", PASSWORD)).statusCode())
                .isEqualTo(201);
        return client;
    }

    private String analyzedBook(Client client, String marker) throws Exception {
        String bookId = json(client.post("/api/v1/books", Map.of("title", "知识-" + marker, "author", "")))
                .get("id").asText();
        StringBuilder text = new StringBuilder("测试小说\n作者：测试\n");
        for (String title : new String[] {"第一章 初见", "第二章 重逢", "第三章 告别"}) {
            text.append(title).append('\n');
            text.append("翠翠在河边等船。".repeat(15)).append('\n');
            text.append("书签：").append(marker).append('\n');
        }
        assertThat(client.upload(bookId, "s.txt", text.toString().getBytes(StandardCharsets.UTF_8),
                null, false, true).statusCode()).isEqualTo(200);
        assertThat(json(client.post("/api/v1/books/" + bookId + "/split", Map.of())).get("count").asInt()).isEqualTo(4);
        assertThat(client.put("/api/v1/ai/settings", Map.of("baseUrl", MOCK_URL, "model", "deepseek-chat",
                "inputPrice", 2.0, "outputPrice", 8.0, "apiKey", API_KEY)).statusCode()).isEqualTo(200);
        client.post("/api/v1/books/" + bookId + "/analysis/start", Map.of());
        awaitStatus(client, bookId, "completed");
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
                exchange.getRequestBody().readAllBytes();
                var root = MAPPER.createObjectNode();
                root.putArray("choices").addObject().putObject("message").put("content", VALID_ANALYSIS);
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

    private static Path temporaryDirectory() {
        try {
            return Files.createTempDirectory("cliff-knowledge-test-");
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

        HttpResponse<String> patch(String path, Object body) throws Exception {
            return send(withCsrf(HttpRequest.newBuilder(uri(path)))
                    .header("Content-Type", "application/json")
                    .method("PATCH", HttpRequest.BodyPublishers.ofString(MAPPER.writeValueAsString(body))).build());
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