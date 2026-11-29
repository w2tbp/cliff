package com.cliff.config;

import com.cliff.common.api.ApiError;
import com.cliff.common.api.ApiException;
import com.fasterxml.jackson.databind.ObjectMapper;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ReadListener;
import jakarta.servlet.ServletException;
import jakarta.servlet.ServletInputStream;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletRequestWrapper;
import jakarta.servlet.http.HttpServletResponse;
import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.util.Set;
import org.springframework.web.filter.OncePerRequestFilter;

public class TransportCryptoFilter extends OncePerRequestFilter {
    private static final Set<String> ENCRYPTED = Set.of(
            "POST /api/v1/auth/login", "POST /api/v1/auth/register", "PUT /api/v1/ai/settings");
    private static final int MAX_BODY = 64 * 1024;

    private final TransportCrypto crypto;
    private final ObjectMapper mapper;

    public TransportCryptoFilter(TransportCrypto crypto, ObjectMapper mapper) {
        this.crypto = crypto;
        this.mapper = mapper;
    }

    @Override
    protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response,
                                    FilterChain chain) throws ServletException, IOException {
        if (!crypto.enabled() || !protectedRequest(request)) {
            chain.doFilter(request, response);
            return;
        }
        byte[] raw = request.getInputStream().readNBytes(MAX_BODY + 1);
        if (raw.length > MAX_BODY) {
            ApiError.write(mapper, response, 413, "PAYLOAD_TOO_LARGE", "请求内容过大");
            return;
        }
        Envelope envelope;
        try {
            envelope = mapper.readValue(raw, Envelope.class);
        } catch (IOException cause) {
            envelope = null;
        }
        if (envelope == null || envelope.v() != 2 || blank(envelope.epk())
                || blank(envelope.iv()) || blank(envelope.ct())) {
            ApiError.write(mapper, response, 400, "CRYPTO_REQUIRED", "请求必须使用传输加密，请刷新页面后重试");
            return;
        }
        byte[] plain;
        try {
            plain = crypto.decrypt(envelope.epk(), envelope.iv(), envelope.ct(), aad(request));
        } catch (ApiException cause) {
            ApiError.write(mapper, response, cause.status().value(), cause.code(), cause.getMessage());
            return;
        }
        chain.doFilter(new DecryptedRequest(request, plain), response);
    }

    private static boolean protectedRequest(HttpServletRequest request) {
        String uri = request.getRequestURI();
        int end = uri.length();
        while (end > 0 && uri.charAt(end - 1) == '/') end--;
        return ENCRYPTED.contains(request.getMethod() + " " + uri.substring(0, end));
    }

    private static byte[] aad(HttpServletRequest request) {
        return (request.getMethod() + " " + request.getRequestURI()).getBytes(StandardCharsets.UTF_8);
    }

    private static boolean blank(String value) {
        return value == null || value.isBlank();
    }

    public record Envelope(int v, String epk, String iv, String ct) { }

    private static final class DecryptedRequest extends HttpServletRequestWrapper {
        private final byte[] body;

        DecryptedRequest(HttpServletRequest request, byte[] body) {
            super(request);
            this.body = body;
        }

        @Override
        public ServletInputStream getInputStream() {
            return new ServletInputStream() {
                private int offset;

                @Override
                public int read() {
                    return offset < body.length ? body[offset++] & 0xff : -1;
                }

                @Override
                public boolean isFinished() {
                    return offset >= body.length;
                }

                @Override
                public boolean isReady() {
                    return true;
                }

                @Override
                public void setReadListener(ReadListener listener) {
                }
            };
        }

        @Override
        public BufferedReader getReader() {
            return new BufferedReader(new InputStreamReader(getInputStream(), StandardCharsets.UTF_8));
        }

        @Override
        public int getContentLength() {
            return body.length;
        }

        @Override
        public long getContentLengthLong() {
            return body.length;
        }
    }
}
