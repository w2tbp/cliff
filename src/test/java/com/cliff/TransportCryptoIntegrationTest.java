package com.cliff;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.io.IOException;
import java.math.BigInteger;
import java.net.CookieManager;
import java.net.CookiePolicy;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.security.KeyFactory;
import java.security.KeyPair;
import java.security.KeyPairGenerator;
import java.security.PublicKey;
import java.security.SecureRandom;
import java.security.interfaces.XECPublicKey;
import java.security.spec.NamedParameterSpec;
import java.security.spec.XECPublicKeySpec;
import java.time.Duration;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.Map;
import javax.crypto.Cipher;
import javax.crypto.KeyAgreement;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.SecretKeySpec;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.test.context.ActiveProfiles;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;

import static org.assertj.core.api.Assertions.assertThat;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT,
        properties = "cliff.transport-encryption=true")
@ActiveProfiles("dev")
class TransportCryptoIntegrationTest {
    static final String PASSWORD = "local-test-password-2026";
    static final Path DATA = temporaryDirectory();
    @LocalServerPort int port;
    @Autowired JdbcTemplate jdbc;
    @Autowired ObjectMapper mapper;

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
    void cryptoParamsArePublicAndExposeX25519Key() throws Exception {
        var response = new Client().get("/api/v1/crypto/params");
        assertThat(response.statusCode()).isEqualTo(200);
        var params = json(response);
        assertThat(params.get("enabled").asBoolean()).isTrue();
        assertThat(params.get("algorithm").asText()).isEqualTo("X25519-HKDF-SHA256-AES-256-GCM");
        assertThat(Base64.getDecoder().decode(params.get("publicKey").asText())).hasSize(32);
    }

    @Test
    void plaintextAndTamperedCredentialsAreRejected() throws Exception {
        var client = new Client();
        String csrf = client.csrf();
        var plaintext = client.rawPost("/api/v1/auth/register", credentials("reader"), csrf);
        assertThat(plaintext.statusCode()).isEqualTo(400);
        assertThat(error(plaintext).get("errorCode").asText()).isEqualTo("CRYPTO_REQUIRED");

        Map<String, Object> tampered = new LinkedHashMap<>();
        tampered.put("v", 2);
        tampered.put("epk", Base64.getEncoder().encodeToString(new byte[32]));
        tampered.put("iv", Base64.getEncoder().encodeToString(new byte[12]));
        tampered.put("ct", Base64.getEncoder().encodeToString(new byte[16]));
        var rejected = client.send("POST", "/api/v1/auth/register", mapper.writeValueAsString(tampered), csrf);
        assertThat(rejected.statusCode()).isEqualTo(400);
        assertThat(error(rejected).get("errorCode").asText()).isEqualTo("CRYPTO_INVALID");
        assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM accounts", Integer.class)).isZero();
    }

    @Test
    void encryptedRegistrationAndLoginFlowCompletes() throws Exception {
        var client = new Client();
        String csrf = client.csrf();
        var register = client.encryptedPost("/api/v1/auth/register", credentials("reader"), csrf);
        assertThat(register.statusCode()).isEqualTo(201);
        assertThat(register.body()).doesNotContain(PASSWORD, "password");
        assertThat(client.get("/api/v1/auth/me").statusCode()).isEqualTo(200);

        assertThat(client.rawPost("/api/v1/auth/logout", Map.of(), client.csrf()).statusCode()).isEqualTo(204);
        assertThat(client.get("/api/v1/auth/me").statusCode()).isEqualTo(401);

        var login = client.encryptedPost("/api/v1/auth/login", credentials("reader"), client.csrf());
        assertThat(login.statusCode()).isEqualTo(200);
        assertThat(json(login).get("username").asText()).isEqualTo("reader");
        assertThat(client.get("/api/v1/auth/me").statusCode()).isEqualTo(200);
    }

    @Test
    void encryptedModelSettingsReachesValidation() throws Exception {
        var client = new Client();
        client.encryptedPost("/api/v1/auth/register", credentials("reader"), client.csrf());
        Map<String, Object> settings = Map.of("baseUrl", "ftp://example.com", "model", "deepseek-chat",
                "inputPrice", 2, "outputPrice", 8, "apiKey", "");
        var plaintext = client.rawPut("/api/v1/ai/settings", settings, client.csrf());
        assertThat(plaintext.statusCode()).isEqualTo(400);
        assertThat(error(plaintext).get("errorCode").asText()).isEqualTo("CRYPTO_REQUIRED");

        var encrypted = client.encryptedPut("/api/v1/ai/settings", settings, client.csrf());
        assertThat(encrypted.statusCode()).isEqualTo(400);
        assertThat(error(encrypted).get("errorCode").asText()).isEqualTo("INVALID_BASE_URL");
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
        try {
            return Files.createTempDirectory("cliff-crypto-test-");
        } catch (IOException exception) {
            throw new ExceptionInInitializerError(exception);
        }
    }

    private class Client {
        final CookieManager cookies = new CookieManager(null, CookiePolicy.ACCEPT_ALL);
        final HttpClient http = HttpClient.newBuilder()
                .cookieHandler(cookies).connectTimeout(Duration.ofSeconds(10)).build();
        JsonNode params;

        HttpResponse<String> get(String path) throws Exception {
            return http.send(HttpRequest.newBuilder(uri(path)).timeout(Duration.ofSeconds(20)).GET().build(),
                    HttpResponse.BodyHandlers.ofString());
        }

        String csrf() throws Exception {
            return json(get("/api/v1/auth/csrf")).get("token").asText();
        }

        HttpResponse<String> rawPost(String path, Object body, String csrf) throws Exception {
            return send("POST", path, mapper.writeValueAsString(body), csrf);
        }

        HttpResponse<String> rawPut(String path, Object body, String csrf) throws Exception {
            return send("PUT", path, mapper.writeValueAsString(body), csrf);
        }

        HttpResponse<String> encryptedPost(String path, Object body, String csrf) throws Exception {
            return send("POST", path,
                    envelope(params(), "POST " + path, mapper.writeValueAsString(body)), csrf);
        }

        HttpResponse<String> encryptedPut(String path, Object body, String csrf) throws Exception {
            return send("PUT", path,
                    envelope(params(), "PUT " + path, mapper.writeValueAsString(body)), csrf);
        }

        HttpResponse<String> send(String method, String path, String body, String csrf) throws Exception {
            var builder = HttpRequest.newBuilder(uri(path)).timeout(Duration.ofSeconds(20))
                    .header("Content-Type", "application/json")
                    .header("X-CSRF-TOKEN", csrf);
            return http.send(builder.method(method, HttpRequest.BodyPublishers.ofString(body)).build(),
                    HttpResponse.BodyHandlers.ofString());
        }

        JsonNode params() throws Exception {
            if (params == null) params = json(get("/api/v1/crypto/params"));
            return params;
        }

        URI uri(String path) {
            return URI.create("http://127.0.0.1:" + port + path);
        }
    }

    private String envelope(JsonNode params, String aad, String plain) throws Exception {
        byte[] serverRaw = Base64.getDecoder().decode(params.get("publicKey").asText());
        byte[] reversed = new byte[serverRaw.length];
        for (int index = 0; index < serverRaw.length; index++) reversed[index] = serverRaw[serverRaw.length - 1 - index];
        PublicKey server = KeyFactory.getInstance("X25519").generatePublic(
                new XECPublicKeySpec(NamedParameterSpec.X25519, new BigInteger(1, reversed)));

        KeyPair client = KeyPairGenerator.getInstance("X25519").generateKeyPair();
        KeyAgreement agreement = KeyAgreement.getInstance("X25519");
        agreement.init(client.getPrivate());
        agreement.doPhase(server, true);
        byte[] key = hkdf(agreement.generateSecret());
        byte[] iv = new byte[12];
        new SecureRandom().nextBytes(iv);
        Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
        cipher.init(Cipher.ENCRYPT_MODE, new SecretKeySpec(key, "AES"), new GCMParameterSpec(128, iv));
        cipher.updateAAD(aad.getBytes(StandardCharsets.UTF_8));
        Map<String, Object> envelope = new LinkedHashMap<>();
        envelope.put("v", 2);
        envelope.put("epk", Base64.getEncoder().encodeToString(
                littleEndian(((XECPublicKey) client.getPublic()).getU())));
        envelope.put("iv", Base64.getEncoder().encodeToString(iv));
        envelope.put("ct", Base64.getEncoder().encodeToString(
                cipher.doFinal(plain.getBytes(StandardCharsets.UTF_8))));
        return mapper.writeValueAsString(envelope);
    }

    private static byte[] hkdf(byte[] shared) throws Exception {
        javax.crypto.Mac mac = javax.crypto.Mac.getInstance("HmacSHA256");
        mac.init(new SecretKeySpec(new byte[32], "HmacSHA256"));
        byte[] prk = mac.doFinal(shared);
        mac.init(new SecretKeySpec(prk, "HmacSHA256"));
        mac.update("cliff-transport-v2".getBytes(StandardCharsets.UTF_8));
        mac.update((byte) 1);
        return java.util.Arrays.copyOf(mac.doFinal(), 32);
    }

    private static byte[] littleEndian(BigInteger value) {
        byte[] bigEndian = value.toByteArray();
        int start = 0;
        while (start < bigEndian.length - 1 && bigEndian[start] == 0) start++;
        byte[] bytes = new byte[32];
        for (int index = start; index < bigEndian.length; index++) {
            bytes[bigEndian.length - 1 - index] = bigEndian[index];
        }
        return bytes;
    }
}
