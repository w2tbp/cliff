package com.cliff.config;

import com.cliff.auth.AuthRateLimitFilter;
import com.cliff.config.CliffProperties;
import com.cliff.config.SecurityConfig;
import com.cliff.config.TransportFilter;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.nio.file.Path;
import org.junit.jupiter.api.Test;
import org.springframework.mock.env.MockEnvironment;
import org.springframework.mock.web.MockFilterChain;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.mock.web.MockHttpServletResponse;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class SecurityBoundaryTest {
    private final ObjectMapper mapper = new ObjectMapper();

    @Test
    void productionRejectsHttpEvenWithSpoofedForwardedHeaders() throws Exception {
        var request = new MockHttpServletRequest("POST", "/api/auth/login");
        request.addHeader("X-Forwarded-Proto", "https");
        request.addHeader("Forwarded", "proto=https");
        var response = new MockHttpServletResponse();
        var chain = new MockFilterChain();
        new TransportFilter(true, mapper).doFilter(request, response, chain);
        assertThat(response.getStatus()).isEqualTo(426);
        assertThat(chain.getRequest()).isNull();
        assertThat(response.getContentAsString()).contains("TLS_REQUIRED");
    }

    @Test
    void productionAllowsTls() throws Exception {
        var request = new MockHttpServletRequest("GET", "/api/health");
        request.setSecure(true);
        var chain = new MockFilterChain();
        new TransportFilter(true, mapper).doFilter(request, new MockHttpServletResponse(), chain);
        assertThat(chain.getRequest()).isNotNull();
    }

    @Test
    void developmentRejectsRemoteAddressesAndDnsRebinding() throws Exception {
        for (boolean remote : new boolean[]{true, false}) {
            var request = new MockHttpServletRequest("POST", "/api/auth/login");
            request.setRemoteAddr(remote ? "192.0.2.4" : "127.0.0.1");
            request.setServerName(remote ? "localhost" : "untrusted.example");
            var response = new MockHttpServletResponse();
            new TransportFilter(false, mapper).doFilter(request, response, new MockFilterChain());
            assertThat(response.getStatus()).isEqualTo(403);
        }
    }

    @Test
    void disablingTlsRequiresExplicitDevProfileAndLoopbackBinding() {
        var properties = new CliffProperties(Path.of("data"), false, false, 10);
        var environment = new MockEnvironment().withProperty("server.address", "0.0.0.0");
        environment.setActiveProfiles("dev");
        assertThatThrownBy(() -> new SecurityConfig().transportFilter(properties, environment, mapper))
                .isInstanceOf(IllegalStateException.class);
        var noProfile = new MockEnvironment().withProperty("server.address", "127.0.0.1");
        assertThatThrownBy(() -> new SecurityConfig().transportFilter(properties, noProfile, mapper))
                .isInstanceOf(IllegalStateException.class);
    }

    @Test
    void authenticationAttemptsAreBounded() throws Exception {
        var filter = new AuthRateLimitFilter(2, mapper);
        for (int index = 0; index < 3; index++) {
            var request = new MockHttpServletRequest("POST", "/api/auth/login");
            request.setServletPath("/api/auth/login");
            var response = new MockHttpServletResponse();
            filter.doFilter(request, response, new MockFilterChain());
            assertThat(response.getStatus()).isEqualTo(index < 2 ? 200 : 429);
            if (index == 2) assertThat(response.getHeader("Retry-After")).isEqualTo("600");
        }
    }
}
