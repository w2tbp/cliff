package com.cliff.auth.infrastructure;

import com.cliff.common.api.ApiError;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.github.benmanes.caffeine.cache.Cache;
import com.github.benmanes.caffeine.cache.Caffeine;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.time.Duration;
import java.util.concurrent.atomic.AtomicInteger;
import org.springframework.web.filter.OncePerRequestFilter;

public class AuthRateLimitFilter extends OncePerRequestFilter {
    private final Cache<String, AtomicInteger> attempts = Caffeine.newBuilder()
            .maximumSize(10000).expireAfterWrite(Duration.ofMinutes(10)).build();
    private final int limit;
    private final ObjectMapper mapper;

    public AuthRateLimitFilter(int limit, ObjectMapper mapper) {
        this.limit = limit;
        this.mapper = mapper;
    }

    @Override
    protected boolean shouldNotFilter(HttpServletRequest request) {
        return !("GET".equals(request.getMethod()) && "/api/v1/auth/csrf".equals(request.getServletPath()))
                && !("POST".equals(request.getMethod()) && ("/api/v1/auth/login".equals(request.getServletPath())
                || "/api/v1/auth/register".equals(request.getServletPath())));
    }

    @Override
    protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response,
                                    FilterChain chain) throws ServletException, IOException {
        boolean csrfRequest = "/api/v1/auth/csrf".equals(request.getServletPath());
        String key = (csrfRequest ? "csrf:" : "auth:") + request.getRemoteAddr();
        int allowed = csrfRequest ? Math.max(60, limit * 4) : limit;
        if (attempts.get(key, ignored -> new AtomicInteger()).incrementAndGet() > allowed) {
            response.setHeader("Retry-After", "600");
            ApiError.write(mapper, response, 429, "RATE_LIMITED", "尝试过于频繁，请十分钟后再试");
            return;
        }
        chain.doFilter(request, response);
    }
}
