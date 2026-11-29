package com.cliff;

import com.cliff.infrastructure.storage.PrivateStorage;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.io.IOException;
import java.net.CookieManager;
import java.net.CookiePolicy;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Duration;
import java.time.Instant;
import java.util.Base64;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.session.Session;
import org.springframework.session.SessionRepository;
import org.springframework.test.context.ActiveProfiles;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;

import static org.assertj.core.api.Assertions.assertThat;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT,
        properties = "cliff.auth-attempts-per-window=100")
@ActiveProfiles("dev")
class ApiIntegrationTest {
    static final String PASSWORD = "local-test-password-2026";
    static final Path DATA = temporaryDirectory();
    @LocalServerPort int port;
    @Autowired JdbcTemplate jdbc;
    @Autowired ObjectMapper mapper;
    @Autowired PasswordEncoder passwords;
    @Autowired PrivateStorage storage;
    @Autowired SessionRepository<?> sessions;

    @DynamicPropertySource
    static void properties(DynamicPropertyRegistry registry) {
        registry.add("cliff.data-dir", DATA::toString);
    }

    @BeforeEach
    void clearDatabase() {
        jdbc.update("DELETE FROM SPRING_SESSION_ATTRIBUTES");
        jdbc.update("DELETE FROM SPRING_SESSION");
        jdbc.update("DELETE FROM books");
        jdbc.update("DELETE FROM accounts");
    }

    @Test
    void bootstrapRegistrationPersistsAccountSessionAndClosesRegistration() throws Exception {
        var client = new Client();
        assertThat(json(client.get("/api/v1/auth/status")).get("registrationAllowed").asBoolean()).isTrue();
        var result = client.post("/api/v1/auth/register", credentials("reader"));
        assertThat(result.statusCode()).isEqualTo(201);
        assertThat(json(result).get("username").asText()).isEqualTo("reader");
        assertThat(result.body()).doesNotContain("password", "hash");
        assertThat(client.get("/api/v1/auth/me").statusCode()).isEqualTo(200);
        assertThat(jdbc.queryForObject("SELECT password_hash FROM accounts", String.class))
                .startsWith("$argon2id$").doesNotContain(PASSWORD);
        assertThat(jdbc.queryForObject(
                "SELECT COUNT(*) FROM SPRING_SESSION WHERE PRINCIPAL_NAME = 'reader'", Integer.class)).isEqualTo(1);
        assertThat(json(client.get("/api/v1/auth/status")).get("registrationAllowed").asBoolean()).isFalse();
        var other = new Client();
        assertThat(other.post("/api/v1/auth/register", credentials("stranger")).statusCode()).isEqualTo(403);
        assertThat(client.cookies.getCookieStore().getCookies())
                .anyMatch(cookie -> cookie.getName().equals("CLIFF_SESSION") && cookie.isHttpOnly());
        assertThat(result.headers().firstValue("set-cookie").orElseThrow()).contains("SameSite=Strict");
    }

    @Test
    void loginRotatesSessionAndLogoutRevokesIt() throws Exception {
        seedAccount("reader");
        var client = new Client();
        client.get("/api/v1/auth/csrf");
        String before = client.sessionCookie();
        assertThat(client.post("/api/v1/auth/login", credentials("reader")).statusCode()).isEqualTo(200);
        assertThat(client.sessionCookie()).isNotEqualTo(before);
        assertThat(client.post("/api/v1/auth/logout", Map.of()).statusCode()).isEqualTo(204);
        assertThat(client.get("/api/v1/auth/me").statusCode()).isEqualTo(401);
        assertThat(jdbc.queryForObject(
                "SELECT COUNT(*) FROM SPRING_SESSION WHERE PRINCIPAL_NAME = 'reader'", Integer.class)).isZero();
    }

    @Test
    void staleConcurrentSessionSaveCannotUndoLoginRotation() throws Exception {
        verifyStaleSession(sessions);
    }

    private <S extends Session> void verifyStaleSession(SessionRepository<S> repository) throws Exception {
        seedAccount("reader");
        var client = new Client();
        client.get("/api/v1/auth/csrf");
        String oldCookie = client.sessionCookie();
        String oldId = new String(Base64.getDecoder().decode(oldCookie), java.nio.charset.StandardCharsets.UTF_8);
        S stale = repository.findById(oldId);
        assertThat(stale).isNotNull();
        assertThat(client.post("/api/v1/auth/login", credentials("reader")).statusCode()).isEqualTo(200);
        stale.setLastAccessedTime(Instant.now());
        repository.save(stale);
        assertThat(repository.findById(oldId)).isNull();
        var replay = HttpClient.newHttpClient().send(HttpRequest.newBuilder(client.uri("/api/v1/auth/me"))
                .header("Cookie", "CLIFF_SESSION=" + oldCookie).GET().build(), HttpResponse.BodyHandlers.ofString());
        assertThat(replay.statusCode()).isEqualTo(401);
        assertThat(client.get("/api/v1/auth/me").statusCode()).isEqualTo(200);
    }

    @Test
    void invalidPasswordsAndAnonymousAccessAreDenied() throws Exception {
        seedAccount("reader");
        var client = new Client();
        assertThat(client.get("/api/v1/books").statusCode()).isEqualTo(401);
        var failure = client.post("/api/v1/auth/login",
                Map.of("username", "reader", "password", "incorrect-long-password"));
        assertThat(failure.statusCode()).isEqualTo(401);
        assertThat(error(failure).get("errorCode").asText()).isEqualTo("INVALID_CREDENTIALS");
        assertThat(client.get("/api/v1/auth/me").statusCode()).isEqualTo(401);
    }

    @Test
    void csrfIsRequiredForRegistrationLoginAndBookWrites() throws Exception {
        var client = new Client();
        assertThat(client.rawPost("/api/v1/auth/register", credentials("reader"), null).statusCode()).isEqualTo(403);
        seedAccount("reader");
        assertThat(client.rawPost("/api/v1/auth/login", credentials("reader"), null).statusCode()).isEqualTo(403);
        client.post("/api/v1/auth/login", credentials("reader"));
        assertThat(client.rawPost("/api/v1/books", Map.of("title", "小说", "author", ""), null).statusCode()).isEqualTo(403);
    }

    @Test
    void booksArePrivateAndOwnerCannotBeOverridden() throws Exception {
        seedAccount("reader_a");
        seedAccount("reader_b");
        var a = new Client();
        var b = new Client();
        a.post("/api/v1/auth/login", credentials("reader_a"));
        b.post("/api/v1/auth/login", credentials("reader_b"));
        var created = a.post("/api/v1/books", Map.of("title", "  边城  ", "author", "沈从文"));
        assertThat(created.statusCode()).isEqualTo(201);
        assertThat(json(created).get("title").asText()).isEqualTo("边城");
        String id = json(created).get("id").asText();
        assertThat(a.get("/api/v1/books/" + id).statusCode()).isEqualTo(200);
        assertThat(b.get("/api/v1/books/" + id).statusCode()).isEqualTo(403);
        assertThat(json(b.get("/api/v1/books"))).isEmpty();
        assertThat(json(a.get("/api/v1/books"))).hasSize(1);
        assertThat(b.post("/api/v1/books",
                Map.of("title", "冒名", "author", "", "ownerId", "reader_a")).statusCode()).isEqualTo(400);
        assertThat(a.get("/api/v1/books/" + UUID.randomUUID()).statusCode()).isEqualTo(404);
    }

    @Test
    void invalidFieldsAreRejectedWithoutEchoingInput() throws Exception {
        var client = new Client();
        var shortPassword = client.post("/api/v1/auth/register",
                Map.of("username", "reader", "password", "short12"));
        assertThat(shortPassword.statusCode()).isEqualTo(400);
        assertThat(shortPassword.body()).doesNotContain("short12");
        client.post("/api/v1/auth/register", credentials("reader"));
        assertThat(client.post("/api/v1/books", Map.of("title", " ", "author", "")).statusCode()).isEqualTo(400);
        assertThat(client.post("/api/v1/books",
                Map.of("title", "长".repeat(121), "author", "")).statusCode()).isEqualTo(400);
        assertThat(client.post("/api/v1/books",
                Map.of("title", "书名", "author", "", "unknown", true)).statusCode()).isEqualTo(400);
    }

    @Test
    void expiredPersistentSessionCannotBeUsed() throws Exception {
        var client = new Client();
        client.post("/api/v1/auth/register", credentials("reader"));
        jdbc.update("UPDATE SPRING_SESSION SET LAST_ACCESS_TIME = 0, EXPIRY_TIME = 0");
        assertThat(client.get("/api/v1/auth/me").statusCode()).isEqualTo(401);
    }

    @Test
    void expiredSessionPostCanRefreshCsrfThenReceivesUnauthorized() throws Exception {
        var client = new Client();
        client.post("/api/v1/auth/register", credentials("reader"));
        String previousToken = json(client.get("/api/v1/auth/csrf")).get("token").asText();
        jdbc.update("UPDATE SPRING_SESSION SET LAST_ACCESS_TIME = 0, EXPIRY_TIME = 0");
        var rejected = client.rawPost("/api/v1/books", Map.of("title", "小说", "author", ""), previousToken);
        assertThat(rejected.statusCode()).isEqualTo(403);
        assertThat(error(rejected).get("errorCode").asText()).isEqualTo("CSRF_INVALID");
        assertThat(client.post("/api/v1/books", Map.of("title", "小说", "author", "")).statusCode()).isEqualTo(401);
        assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM books", Integer.class)).isZero();
    }

    @Test
    void databaseUsesWalForeignKeysAndVersionedMigration() {
        assertThat(jdbc.queryForObject("PRAGMA journal_mode", String.class)).isEqualToIgnoringCase("wal");
        assertThat(jdbc.queryForObject("PRAGMA foreign_keys", Integer.class)).isEqualTo(1);
        assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM DATABASECHANGELOG", Integer.class)).isEqualTo(6);
    }

    @Test
    void privateFilesAndDatabaseHaveNoPublicRoutes() throws Exception {
        var client = new Client();
        client.post("/api/v1/auth/register", credentials("reader"));
        Files.writeString(storage.originalsDirectory().resolve("private-test.txt"), "private-sentinel");
        for (String path : new String[]{"/data/cliff.db", "/private/private-test.txt", "/db/001-initial.sql"}) {
            var response = client.get(path);
            assertThat(response.statusCode()).isIn(403, 404);
            assertThat(response.body()).doesNotContain("private-sentinel", "CREATE TABLE");
        }
    }

    @Test
    void concurrentBootstrapRequestsCreateOnlyOneAccount() throws Exception {
        var a = new Client();
        var b = new Client();
        String tokenA = json(a.get("/api/v1/auth/csrf")).get("token").asText();
        String tokenB = json(b.get("/api/v1/auth/csrf")).get("token").asText();
        var first = CompletableFuture.supplyAsync(() -> uncheckedPost(a, "reader_a", tokenA));
        var second = CompletableFuture.supplyAsync(() -> uncheckedPost(b, "reader_b", tokenB));
        assertThat(new int[]{first.get(), second.get()}).containsExactlyInAnyOrder(201, 403);
        assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM accounts", Integer.class)).isEqualTo(1);
    }

    @Test
    void healthReportsOnlyAvailability() throws Exception {
        var response = new Client().get("/api/v1/health");
        assertThat(response.statusCode()).isEqualTo(200);
        assertThat(json(response)).isEqualTo(mapper.readTree("{\"status\":\"UP\"}"));
    }

    private int uncheckedPost(Client client, String username, String csrf) {
        try { return client.rawPost("/api/v1/auth/register", credentials(username), csrf).statusCode(); }
        catch (Exception exception) { throw new RuntimeException(exception); }
    }

    private void seedAccount(String username) {
        jdbc.update("INSERT INTO accounts(id, username, password_hash, created_at) VALUES (?, ?, ?, ?)",
                UUID.randomUUID().toString(), username, passwords.encode(PASSWORD), Instant.now().toString());
    }

    private Map<String, String> credentials(String username) {
        return Map.of("username", username, "password", PASSWORD);
    }

    private JsonNode json(HttpResponse<String> response) throws IOException {
        return mapper.readTree(response.body()).path("data");
    }

    private JsonNode error(HttpResponse<String> response) throws IOException {
        return mapper.readTree(response.body());
    }

    private static Path temporaryDirectory() {
        try { return Files.createTempDirectory("cliff-api-test-"); }
        catch (IOException exception) { throw new ExceptionInInitializerError(exception); }
    }

    private class Client {
        final CookieManager cookies = new CookieManager(null, CookiePolicy.ACCEPT_ALL);
        final HttpClient http = HttpClient.newBuilder()
                .cookieHandler(cookies).connectTimeout(Duration.ofSeconds(10)).build();

        HttpResponse<String> get(String path) throws Exception {
            return http.send(HttpRequest.newBuilder(uri(path)).timeout(Duration.ofSeconds(20)).GET().build(),
                    HttpResponse.BodyHandlers.ofString());
        }

        HttpResponse<String> post(String path, Object body) throws Exception {
            String csrf = json(get("/api/v1/auth/csrf")).get("token").asText();
            return rawPost(path, body, csrf);
        }

        HttpResponse<String> rawPost(String path, Object body, String csrf) throws Exception {
            var builder = HttpRequest.newBuilder(uri(path)).timeout(Duration.ofSeconds(20))
                    .header("Content-Type", "application/json");
            if (csrf != null) builder.header("X-CSRF-TOKEN", csrf);
            return http.send(builder.POST(HttpRequest.BodyPublishers.ofString(mapper.writeValueAsString(body))).build(),
                    HttpResponse.BodyHandlers.ofString());
        }

        String sessionCookie() {
            return cookies.getCookieStore().getCookies().stream()
                    .filter(cookie -> cookie.getName().equals("CLIFF_SESSION"))
                    .findFirst().orElseThrow().getValue();
        }

        URI uri(String path) {
            return URI.create("http://127.0.0.1:" + port + path);
        }
    }
}
