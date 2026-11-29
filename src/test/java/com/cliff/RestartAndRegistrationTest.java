package com.cliff;

import com.fasterxml.jackson.databind.ObjectMapper;
import java.net.CookieManager;
import java.net.CookiePolicy;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.file.Path;
import java.time.Duration;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;
import org.springframework.boot.builder.SpringApplicationBuilder;
import org.springframework.boot.web.servlet.context.ServletWebServerApplicationContext;
import org.springframework.jdbc.core.JdbcTemplate;

import static org.assertj.core.api.Assertions.assertThat;

class RestartAndRegistrationTest {
    @TempDir Path directory;
    private final ObjectMapper mapper = new ObjectMapper();
    private final HttpClient browser = HttpClient.newBuilder()
            .cookieHandler(new CookieManager(null, CookiePolicy.ACCEPT_ALL)).build();
    private int port;

    @Test
    void duplicateUsernameIsConflictAndSessionsSurviveRestartButNotLogout() throws Exception {
        try (var context = start(true, 20)) {
            port = context.getWebServer().getPort();
            assertThat(post("/api/v1/auth/register",
                    "{\"username\":\"Reader\",\"password\":\"restart-test-password\"}").statusCode()).isEqualTo(201);
            var duplicate = post("/api/v1/auth/register",
                    "{\"username\":\"READER\",\"password\":\"another-test-password\"}");
            assertThat(duplicate.statusCode()).isEqualTo(409);
            assertThat(mapper.readTree(duplicate.body()).get("errorCode").asText()).isEqualTo("USERNAME_EXISTS");
            assertThat(post("/api/v1/books", "{\"title\":\"重启后保留\",\"author\":\"\"}").statusCode()).isEqualTo(201);
        }
        try (var context = start(false, 20)) {
            port = context.getWebServer().getPort();
            assertThat(get(browser, "/api/v1/auth/me").statusCode()).isEqualTo(200);
            assertThat(mapper.readTree(get(browser, "/api/v1/books").body()).path("data")).hasSize(1);
            assertThat(post("/api/v1/auth/logout", "{}").statusCode()).isEqualTo(204);
        }
        try (var context = start(false, 20)) {
            port = context.getWebServer().getPort();
            assertThat(get(browser, "/api/v1/auth/me").statusCode()).isEqualTo(401);
            assertThat(context.getBean(JdbcTemplate.class)
                    .queryForObject("SELECT COUNT(*) FROM books", Integer.class)).isEqualTo(1);
        }
    }

    @Test
    void entryLimiterRunsBeforeCsrfAndAnonymousSessionCreation() throws Exception {
        try (var context = start(false, 2)) {
            port = context.getWebServer().getPort();
            var anonymous = HttpClient.newHttpClient();
            for (int index = 0; index < 3; index++) {
                var response = anonymous.send(HttpRequest.newBuilder(uri("/api/v1/auth/login"))
                        .POST(HttpRequest.BodyPublishers.ofString("{}"))
                        .header("Content-Type", "application/json").build(), HttpResponse.BodyHandlers.ofString());
                assertThat(response.statusCode()).isEqualTo(index < 2 ? 403 : 429);
            }
            var jdbc = context.getBean(JdbcTemplate.class);
            int before = jdbc.queryForObject("SELECT COUNT(*) FROM SPRING_SESSION", Integer.class);
            for (int index = 0; index < 61; index++) {
                assertThat(get(anonymous, "/api/v1/auth/csrf").statusCode()).isEqualTo(index < 60 ? 200 : 429);
            }
            assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM SPRING_SESSION", Integer.class))
                    .isEqualTo(before + 60);
        }
    }

    private ServletWebServerApplicationContext start(boolean registrationOpen, int attempts) {
        return (ServletWebServerApplicationContext) new SpringApplicationBuilder(CliffApplication.class).profiles("dev")
                .run("--server.port=0", "--cliff.data-dir=" + directory,
                        "--cliff.registration-open=" + registrationOpen, "--cliff.auth-attempts-per-window=" + attempts,
                        "--spring.main.banner-mode=off", "--logging.level.root=WARN");
    }

    private HttpResponse<String> post(String path, String body) throws Exception {
        String token = mapper.readTree(get(browser, "/api/v1/auth/csrf").body()).path("data").get("token").asText();
        return browser.send(HttpRequest.newBuilder(uri(path)).timeout(Duration.ofSeconds(20))
                .header("Content-Type", "application/json").header("X-CSRF-TOKEN", token)
                .POST(HttpRequest.BodyPublishers.ofString(body)).build(), HttpResponse.BodyHandlers.ofString());
    }

    private HttpResponse<String> get(HttpClient client, String path) throws Exception {
        return client.send(HttpRequest.newBuilder(uri(path)).timeout(Duration.ofSeconds(20)).GET().build(),
                HttpResponse.BodyHandlers.ofString());
    }

    private URI uri(String path) {
        return URI.create("http://127.0.0.1:" + port + path);
    }
}
