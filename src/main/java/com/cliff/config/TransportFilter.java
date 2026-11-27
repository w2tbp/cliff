package com.cliff.config;

import com.cliff.web.ApiError;
import com.fasterxml.jackson.databind.ObjectMapper;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.util.Set;
import org.springframework.web.filter.OncePerRequestFilter;

public class TransportFilter extends OncePerRequestFilter {
    private static final Set<String> LOOPBACK = Set.of("127.0.0.1", "::1", "0:0:0:0:0:0:0:1");
    private static final Set<String> LOCAL_HOSTS = Set.of("localhost", "127.0.0.1", "::1", "[::1]", "0:0:0:0:0:0:0:1");
    private final boolean requireTls;
    private final ObjectMapper mapper;

    public TransportFilter(boolean requireTls, ObjectMapper mapper) {
        this.requireTls = requireTls;
        this.mapper = mapper;
    }

    @Override
    protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response,
                                    FilterChain chain) throws ServletException, IOException {
        if (requireTls && !request.isSecure()) {
            ApiError.write(mapper, response, 426, "TLS_REQUIRED", "生产模式要求加密连接，拒绝明文访问");
            return;
        }
        if (!requireTls && (!LOOPBACK.contains(request.getRemoteAddr())
                || !LOCAL_HOSTS.contains(request.getServerName()))) {
            ApiError.write(mapper, response, 403, "LOCAL_ONLY", "开发模式仅允许本机访问");
            return;
        }
        boolean importing = "POST".equals(request.getMethod()) && request.getRequestURI().endsWith("/import");
        long limit = importing ? 21L * 1024 * 1024 : 16 * 1024;
        if (request.getContentLengthLong() > limit) {
            ApiError.write(mapper, response, 413, "PAYLOAD_TOO_LARGE", "请求内容过大");
            return;
        }
        chain.doFilter(request, response);
    }
}
