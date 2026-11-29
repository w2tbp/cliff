package com.cliff.auth.application;

import com.cliff.auth.application.dto.AccountView;
import com.cliff.auth.infrastructure.AccountRepository;
import com.cliff.common.api.ApiException;
import com.cliff.config.CliffProperties;
import java.time.Instant;
import java.util.Locale;
import java.util.UUID;
import org.springframework.dao.DataAccessException;
import org.springframework.http.HttpStatus;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class AccountService {
    private final AccountRepository accounts;
    private final PasswordEncoder passwords;
    private final CliffProperties properties;
    private final String dummyHash;

    public AccountService(AccountRepository accounts, PasswordEncoder passwords, CliffProperties properties) {
        this.accounts = accounts;
        this.passwords = passwords;
        this.properties = properties;
        this.dummyHash = passwords.encode(UUID.randomUUID().toString());
    }

    public boolean registrationAllowed() {
        return properties.registrationOpen() || accounts.count() == 0;
    }

    @Transactional
    public AccountView register(String username, String password) {
        if (!registrationAllowed()) {
            throw new ApiException(HttpStatus.FORBIDDEN, "REGISTRATION_CLOSED", "注册已关闭，请使用已有账号登录");
        }
        var account = new AccountView(UUID.randomUUID().toString(), username.toLowerCase(Locale.ROOT));
        try {
            accounts.insert(account.id(), account.username(), passwords.encode(password), Instant.now().toString());
        } catch (DataAccessException exception) {
            if (accounts.isUniqueViolation(exception)) {
                throw new ApiException(HttpStatus.CONFLICT, "USERNAME_EXISTS", "该用户名已被使用");
            }
            throw exception;
        }
        return account;
    }

    public AccountView authenticate(String username, String password) {
        var match = accounts.findByUsername(username.toLowerCase(Locale.ROOT));
        String hash = match.map(AccountRepository.AccountRow::passwordHash).orElse(dummyHash);
        if (!passwords.matches(password, hash) || match.isEmpty()) {
            throw new ApiException(HttpStatus.UNAUTHORIZED, "INVALID_CREDENTIALS", "用户名或密码错误");
        }
        var account = match.get();
        return new AccountView(account.id(), account.username());
    }

    public AccountView byUsername(String username) {
        return accounts.findByUsername(username)
                .map(row -> new AccountView(row.id(), row.username()))
                .orElseThrow(() -> new ApiException(HttpStatus.UNAUTHORIZED, "UNAUTHENTICATED", "请重新登录"));
    }
}
