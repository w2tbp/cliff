package com.cliff.config;

import com.cliff.auth.infrastructure.AuthRateLimitFilter;
import com.cliff.common.api.ApiError;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.springframework.boot.web.servlet.FilterRegistrationBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.Ordered;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.crypto.argon2.Argon2PasswordEncoder;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.context.HttpSessionSecurityContextRepository;
import org.springframework.security.web.context.SecurityContextRepository;
import org.springframework.security.web.csrf.CsrfException;
import org.springframework.security.web.csrf.CsrfTokenRepository;
import org.springframework.security.web.csrf.HttpSessionCsrfTokenRepository;
import org.springframework.session.web.http.DefaultCookieSerializer;

@Configuration
public class SecurityConfig {
    @Bean
    PasswordEncoder passwordEncoder() {
        return new Argon2PasswordEncoder(16, 32, 1, 19456, 2);
    }

    @Bean
    SecurityContextRepository securityContextRepository() {
        return new HttpSessionSecurityContextRepository();
    }

    @Bean
    CsrfTokenRepository csrfTokenRepository() {
        return new HttpSessionCsrfTokenRepository();
    }

    @Bean
    DefaultCookieSerializer cookieSerializer() {
        var cookies = new DefaultCookieSerializer();
        cookies.setCookieName("CLIFF_SESSION");
        cookies.setCookiePath("/");
        cookies.setUseHttpOnlyCookie(true);
        cookies.setSameSite("Strict");
        return cookies;
    }

    @Bean
    FilterRegistrationBean<TransportFilter> transportFilter(ObjectMapper mapper) {
        var registration = new FilterRegistrationBean<>(new TransportFilter(mapper));
        registration.setOrder(Ordered.HIGHEST_PRECEDENCE + 1);
        return registration;
    }

    @Bean
    FilterRegistrationBean<AuthRateLimitFilter> authRateLimiter(CliffProperties properties, ObjectMapper mapper) {
        var registration = new FilterRegistrationBean<>(
                new AuthRateLimitFilter(properties.authAttemptsPerWindow(), mapper));
        registration.setOrder(Ordered.HIGHEST_PRECEDENCE + 2);
        return registration;
    }

    @Bean
    FilterRegistrationBean<TransportCryptoFilter> transportCryptoFilter(TransportCrypto crypto, ObjectMapper mapper) {
        var registration = new FilterRegistrationBean<>(new TransportCryptoFilter(crypto, mapper));
        registration.setOrder(Ordered.HIGHEST_PRECEDENCE + 3);
        return registration;
    }

    @Bean
    SecurityFilterChain securityFilterChain(HttpSecurity http, SecurityContextRepository contexts,
                                             CsrfTokenRepository csrfTokens,
                                             ObjectMapper mapper) throws Exception {
        return http
                .authorizeHttpRequests(auth -> auth
                        .requestMatchers("/api/v1/auth/status", "/api/v1/auth/csrf", "/api/v1/auth/login",
                                "/api/v1/auth/register", "/api/v1/crypto/params", "/api/v1/health").permitAll()
                        .requestMatchers("/api/**").authenticated()
                        .requestMatchers("/", "/index.html", "/assets/**", "/favicon.svg", "/error",
                                "/login", "/books/*").permitAll()
                        .anyRequest().denyAll())
                .securityContext(context -> context.securityContextRepository(contexts).requireExplicitSave(true))
                .csrf(csrf -> csrf.csrfTokenRepository(csrfTokens))
                .requestCache(cache -> cache.disable())
                .formLogin(form -> form.disable())
                .httpBasic(basic -> basic.disable())
                .logout(logout -> logout.disable())
                .headers(headers -> headers.contentSecurityPolicy(csp -> csp
                        .policyDirectives("default-src 'self'; script-src 'self'; "
                                + "style-src 'self' 'unsafe-inline'; "
                                + "img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; "
                                + "base-uri 'none'; form-action 'self'")))
                .exceptionHandling(errors -> errors
                        .authenticationEntryPoint((request, response, exception) ->
                                ApiError.write(mapper, response, 401, "UNAUTHENTICATED", "请先登录"))
                        .accessDeniedHandler((request, response, exception) -> {
                            boolean csrf = exception instanceof CsrfException;
                            ApiError.write(mapper, response, 403, csrf ? "CSRF_INVALID" : "FORBIDDEN",
                                    csrf ? "安全令牌已过期，请刷新后重试" : "无权执行此操作");
                        }))
                .build();
    }
}
