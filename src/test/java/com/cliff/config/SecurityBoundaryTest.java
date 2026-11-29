package com.cliff.config;

import com.cliff.auth.infrastructure.AuthRateLimitFilter;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.junit.jupiter.api.Test;
import org.springframework.mock.web.MockFilterChain;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.mock.web.MockHttpServletResponse;

import static org.assertj.core.api.Assertions.assertThat;

class SecurityBoundaryTest {
    private final ObjectMapper mapper = new ObjectMapper();

    @Test
    void authenticationAttemptsAreBounded() throws Exception {
        var filter = new AuthRateLimitFilter(2, mapper);
        for (int index = 0; index < 3; index++) {
            var request = new MockHttpServletRequest("POST", "/api/v1/auth/login");
            request.setServletPath("/api/v1/auth/login");
            var response = new MockHttpServletResponse();
            filter.doFilter(request, response, new MockFilterChain());
            assertThat(response.getStatus()).isEqualTo(index < 2 ? 200 : 429);
            if (index == 2) assertThat(response.getHeader("Retry-After")).isEqualTo("600");
        }
    }

    @Test
    void oversizedRequestIsRejectedBeforeController() throws Exception {
        var request = new MockHttpServletRequest("POST", "/api/v1/books");
        request.setContent(new byte[17 * 1024]);
        var response = new MockHttpServletResponse();
        var chain = new MockFilterChain();
        new TransportFilter(mapper).doFilter(request, response, chain);
        assertThat(response.getStatus()).isEqualTo(413);
        assertThat(response.getContentAsString()).contains("PAYLOAD_TOO_LARGE");
        assertThat(chain.getRequest()).isNull();
    }
}
