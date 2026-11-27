package com.cliff.auth;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import jakarta.validation.Valid;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;
import java.security.Principal;
import java.util.List;
import java.util.Map;
import org.springframework.http.HttpStatus;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.security.web.context.SecurityContextRepository;
import org.springframework.security.web.csrf.CsrfToken;
import org.springframework.security.web.csrf.CsrfTokenRepository;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/auth")
public class AuthController {
    private final AccountService accounts;
    private final SecurityContextRepository contexts;
    private final CsrfTokenRepository csrfTokens;

    public AuthController(AccountService accounts, SecurityContextRepository contexts, CsrfTokenRepository csrfTokens) {
        this.accounts = accounts;
        this.contexts = contexts;
        this.csrfTokens = csrfTokens;
    }

    @GetMapping("/status")
    Map<String, Boolean> status() {
        return Map.of("registrationAllowed", accounts.registrationAllowed());
    }

    @GetMapping("/csrf")
    Map<String, String> csrf(CsrfToken token) {
        return Map.of("token", token.getToken(), "headerName", token.getHeaderName());
    }

    @PostMapping("/register")
    @ResponseStatus(HttpStatus.CREATED)
    AccountService.AccountView register(@Valid @RequestBody Credentials credentials,
                                       HttpServletRequest request, HttpServletResponse response) {
        var account = accounts.register(credentials.username(), credentials.password());
        signIn(account, request, response);
        return account;
    }

    @PostMapping("/login")
    AccountService.AccountView login(@Valid @RequestBody Credentials credentials,
                                    HttpServletRequest request, HttpServletResponse response) {
        var account = accounts.authenticate(credentials.username(), credentials.password());
        signIn(account, request, response);
        return account;
    }

    @GetMapping("/me")
    AccountService.AccountView me(Principal principal) {
        return accounts.byUsername(principal.getName());
    }

    @PostMapping("/logout")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    void logout(HttpServletRequest request) {
        var session = request.getSession(false);
        if (session != null) session.invalidate();
        SecurityContextHolder.clearContext();
    }

    private void signIn(AccountService.AccountView account, HttpServletRequest request, HttpServletResponse response) {
        var previous = request.getSession(false);
        if (previous != null) previous.invalidate();
        request.getSession(true);
        var authentication = UsernamePasswordAuthenticationToken.authenticated(
                account.username(), null, List.of(new SimpleGrantedAuthority("ROLE_USER")));
        var context = SecurityContextHolder.createEmptyContext();
        context.setAuthentication(authentication);
        SecurityContextHolder.setContext(context);
        contexts.saveContext(context, request, response);
        csrfTokens.saveToken(null, request, response);
    }

    public record Credentials(
            @NotBlank @Pattern(regexp = "[A-Za-z0-9_]{3,32}") String username,
            @NotBlank @Size(min = 12, max = 128) String password) { }
}
