package com.cliff.config;

import com.fasterxml.jackson.databind.ObjectMapper;
import jakarta.servlet.http.HttpServletRequest;
import java.math.BigInteger;
import java.nio.charset.StandardCharsets;
import java.nio.file.Path;
import java.security.KeyFactory;
import java.security.KeyPair;
import java.security.KeyPairGenerator;
import java.security.PublicKey;
import java.security.SecureRandom;
import java.security.interfaces.XECPublicKey;
import java.security.spec.NamedParameterSpec;
import java.security.spec.XECPublicKeySpec;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.Map;
import javax.crypto.Cipher;
import javax.crypto.KeyAgreement;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.SecretKeySpec;
import org.junit.jupiter.api.Test;
import org.springframework.mock.web.MockFilterChain;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.mock.web.MockHttpServletResponse;

import static org.assertj.core.api.Assertions.assertThat;

class TransportCryptoTest {
    private static final byte[] HKDF_SALT = new byte[32];
    private static final byte[] HKDF_INFO = "cliff-transport-v2".getBytes(StandardCharsets.UTF_8);
    private static final String LOGIN_BODY = "{\"username\":\"reader\",\"password\":\"password-123\"}";
    private static final String SETTINGS_BODY = "{\"baseUrl\":\"https://api.deepseek.com\",\"model\":\"deepseek-chat\","
            + "\"inputPrice\":2,\"outputPrice\":8,\"apiKey\":\"sk-local-test\"}";
    private final ObjectMapper mapper = new ObjectMapper();

    @Test
    void disabledEncryptionLeavesRequestsUntouched() throws Exception {
        var crypto = crypto(false);
        assertThat(crypto.enabled()).isFalse();
        assertThat(crypto.params().enabled()).isFalse();
        assertThat(crypto.params().publicKey()).isNull();

        var request = jsonRequest("POST", "/api/v1/auth/login", LOGIN_BODY);
        var chain = new MockFilterChain();
        new TransportCryptoFilter(crypto, mapper).doFilter(request, new MockHttpServletResponse(), chain);

        assertThat(chain.getRequest()).isSameAs(request);
        assertThat(readBody(chain)).isEqualTo(LOGIN_BODY);
    }

    @Test
    void paramsExposeAnX25519PublicKey() throws Exception {
        var params = crypto(true).params();
        assertThat(params.enabled()).isTrue();
        assertThat(params.algorithm()).isEqualTo(TransportCrypto.ALGORITHM);
        assertThat(Base64.getDecoder().decode(params.publicKey())).hasSize(32);
    }

    @Test
    void envelopesAreDecryptedForEveryProtectedEndpoint() throws Exception {
        var crypto = crypto(true);
        String[][] cases = {
                {"POST", "/api/v1/auth/login", LOGIN_BODY},
                {"POST", "/api/v1/auth/register", LOGIN_BODY},
                {"PUT", "/api/v1/ai/settings", SETTINGS_BODY},
        };
        for (String[] endpoint : cases) {
            var request = jsonRequest(endpoint[0], endpoint[1],
                    envelope(crypto.params().publicKey(), endpoint[0] + " " + endpoint[1], endpoint[2]));
            var chain = new MockFilterChain();
            var response = new MockHttpServletResponse();
            new TransportCryptoFilter(crypto, mapper).doFilter(request, response, chain);

            assertThat(response.getStatus()).isEqualTo(200);
            assertThat(readBody(chain)).isEqualTo(endpoint[2]);
            assertThat(chain.getRequest().getContentLength())
                    .isEqualTo(endpoint[2].getBytes(StandardCharsets.UTF_8).length);
        }
    }

    @Test
    void plaintextProtectedRequestIsRejected() throws Exception {
        var crypto = crypto(true);
        for (String path : new String[]{"/api/v1/auth/login", "/api/v1/auth/login/"}) {
            var chain = new MockFilterChain();
            var response = new MockHttpServletResponse();
            new TransportCryptoFilter(crypto, mapper)
                    .doFilter(jsonRequest("POST", path, LOGIN_BODY), response, chain);
            assertThat(response.getStatus()).as(path).isEqualTo(400);
            assertThat(response.getContentAsString()).contains("CRYPTO_REQUIRED");
            assertThat(chain.getRequest()).isNull();
        }
    }

    @Test
    void tamperedEnvelopeAndMismatchedPathAreRejected() throws Exception {
        var crypto = crypto(true);
        String key = crypto.params().publicKey();

        var mismatchedPath = new MockHttpServletResponse();
        new TransportCryptoFilter(crypto, mapper).doFilter(
                jsonRequest("POST", "/api/v1/auth/login",
                        envelope(key, "POST /api/v1/auth/register", LOGIN_BODY)),
                mismatchedPath, new MockFilterChain());
        assertThat(mismatchedPath.getStatus()).isEqualTo(400);
        assertThat(mismatchedPath.getContentAsString()).contains("CRYPTO_INVALID");

        Map<String, Object> tampered = new LinkedHashMap<>(mapper.readValue(
                envelope(key, "POST /api/v1/auth/login", LOGIN_BODY), Map.class));
        byte[] cipherText = Base64.getDecoder().decode((String) tampered.get("ct"));
        cipherText[0] ^= 1;
        tampered.put("ct", Base64.getEncoder().encodeToString(cipherText));
        var tamperedResponse = new MockHttpServletResponse();
        new TransportCryptoFilter(crypto, mapper).doFilter(
                jsonRequest("POST", "/api/v1/auth/login", mapper.writeValueAsString(tampered)),
                tamperedResponse, new MockFilterChain());
        assertThat(tamperedResponse.getStatus()).isEqualTo(400);
        assertThat(tamperedResponse.getContentAsString()).contains("CRYPTO_INVALID");
    }

    @Test
    void zeroedClientKeyIsRejected() throws Exception {
        var crypto = crypto(true);
        Map<String, Object> envelope = new LinkedHashMap<>();
        envelope.put("v", 2);
        envelope.put("epk", Base64.getEncoder().encodeToString(new byte[32]));
        envelope.put("iv", Base64.getEncoder().encodeToString(new byte[12]));
        envelope.put("ct", Base64.getEncoder().encodeToString(new byte[16]));
        var response = new MockHttpServletResponse();
        new TransportCryptoFilter(crypto, mapper).doFilter(
                jsonRequest("POST", "/api/v1/auth/login", mapper.writeValueAsString(envelope)),
                response, new MockFilterChain());
        assertThat(response.getStatus()).isEqualTo(400);
        assertThat(response.getContentAsString()).contains("CRYPTO_INVALID");
    }

    @Test
    void unprotectedRequestsAndOtherMethodsPassThrough() throws Exception {
        var crypto = crypto(true);
        var request = jsonRequest("POST", "/api/v1/books", "{\"title\":\"边城\",\"author\":\"\"}");
        var chain = new MockFilterChain();
        new TransportCryptoFilter(crypto, mapper).doFilter(request, new MockHttpServletResponse(), chain);
        assertThat(chain.getRequest()).isSameAs(request);

        var get = new MockHttpServletRequest("GET", "/api/v1/ai/settings");
        var getChain = new MockFilterChain();
        new TransportCryptoFilter(crypto, mapper).doFilter(get, new MockHttpServletResponse(), getChain);
        assertThat(getChain.getRequest()).isSameAs(get);
    }

    private TransportCrypto crypto(boolean enabled) {
        return new TransportCrypto(new CliffProperties(Path.of("data"), false, 10, enabled));
    }

    private MockHttpServletRequest jsonRequest(String method, String path, String body) {
        var request = new MockHttpServletRequest(method, path);
        request.setContentType("application/json");
        request.setContent(body.getBytes(StandardCharsets.UTF_8));
        return request;
    }

    private String envelope(String serverPublicBase64, String aad, String plain) throws Exception {
        KeyPair client = KeyPairGenerator.getInstance("X25519").generateKeyPair();
        KeyAgreement agreement = KeyAgreement.getInstance("X25519");
        agreement.init(client.getPrivate());
        agreement.doPhase(publicKey(serverPublicBase64), true);
        byte[] key = TransportCrypto.hkdf(agreement.generateSecret(), HKDF_SALT, HKDF_INFO);
        byte[] iv = new byte[12];
        new SecureRandom().nextBytes(iv);
        Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
        cipher.init(Cipher.ENCRYPT_MODE, new SecretKeySpec(key, "AES"), new GCMParameterSpec(128, iv));
        cipher.updateAAD(aad.getBytes(StandardCharsets.UTF_8));
        Map<String, Object> envelope = new LinkedHashMap<>();
        envelope.put("v", 2);
        envelope.put("epk", Base64.getEncoder()
                .encodeToString(littleEndian(((XECPublicKey) client.getPublic()).getU())));
        envelope.put("iv", Base64.getEncoder().encodeToString(iv));
        envelope.put("ct", Base64.getEncoder().encodeToString(
                cipher.doFinal(plain.getBytes(StandardCharsets.UTF_8))));
        return mapper.writeValueAsString(envelope);
    }

    private static PublicKey publicKey(String base64) throws Exception {
        byte[] raw = Base64.getDecoder().decode(base64);
        byte[] reversed = new byte[raw.length];
        for (int index = 0; index < raw.length; index++) reversed[index] = raw[raw.length - 1 - index];
        return KeyFactory.getInstance("X25519").generatePublic(
                new XECPublicKeySpec(NamedParameterSpec.X25519, new BigInteger(1, reversed)));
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

    private static String readBody(MockFilterChain chain) throws Exception {
        return new String(((HttpServletRequest) chain.getRequest()).getInputStream().readAllBytes(),
                StandardCharsets.UTF_8);
    }
}
