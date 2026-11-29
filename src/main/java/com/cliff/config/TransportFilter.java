package com.cliff.config;

import com.cliff.common.api.ApiError;
import com.fasterxml.jackson.databind.ObjectMapper;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import org.springframework.web.filter.OncePerRequestFilter;

public class TransportFilter extends OncePerRequestFilter {
    private final ObjectMapper mapper;

    public TransportFilter(ObjectMapper mapper) {
        this.mapper = mapper;
    }

    @Override
    protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response,
                                    FilterChain chain) throws ServletException, IOException {
        boolean importing = "POST".equals(request.getMethod()) && request.getRequestURI().endsWith("/import");
        long limit = importing ? 21L * 1024 * 1024 : 16 * 1024;
        if (request.getContentLengthLong() > limit) {
            ApiError.write(mapper, response, 413, "PAYLOAD_TOO_LARGE", "请求内容过大");
            return;
        }
        chain.doFilter(request, response);
    }
}
