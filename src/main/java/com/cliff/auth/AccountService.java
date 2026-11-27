package com.cliff.auth;

import com.cliff.config.CliffProperties;
import com.cliff.web.ApiException;
import java.time.Instant;
import java.util.List;
import java.util.Locale;
import java.util.UUID;
import org.springframework.dao.DataAccessException;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.sqlite.SQLiteErrorCode;
import org.sqlite.SQLiteException;

@Service
public class AccountService {
    private final JdbcTemplate jdbc;
    private final PasswordEncoder passwords;
    private final CliffProperties properties;
    private final String dummyHash;

    public AccountService(JdbcTemplate jdbc, PasswordEncoder passwords, CliffProperties properties) {
        this.jdbc = jdbc;
        this.passwords = passwords;
        this.properties = properties;
        this.dummyHash = passwords.encode(UUID.randomUUID().toString());
    }

    public boolean registrationAllowed() {
        return properties.registrationOpen()
                || jdbc.queryForObject("SELECT COUNT(*) FROM accounts", Integer.class) == 0;
    }

    @Transactional
    public AccountView register(String username, String password) {
        if (!registrationAllowed()) {
            throw new ApiException(HttpStatus.FORBIDDEN, "REGISTRATION_CLOSED", "注册已关闭，请使用已有账号登录");
        }
        var account = new AccountView(UUID.randomUUID().toString(), username.toLowerCase(Locale.ROOT));
        try {
            jdbc.update("INSERT INTO accounts(id, username, password_hash, created_at) VALUES (?, ?, ?, ?)",
                    account.id(), account.username(), passwords.encode(password), Instant.now().toString());
        } catch (DataAccessException exception) {
            if (exception.getMostSpecificCause() instanceof SQLiteException sqlite
                    && sqlite.getResultCode() == SQLiteErrorCode.SQLITE_CONSTRAINT_UNIQUE) {
                throw new ApiException(HttpStatus.CONFLICT, "USERNAME_EXISTS", "该用户名已被使用");
            }
            throw exception;
        }
        return account;
    }

    public AccountView authenticate(String username, String password) {
        List<AccountRecord> matches = jdbc.query(
                "SELECT id, username, password_hash FROM accounts WHERE username = ?",
                (row, index) -> new AccountRecord(
                        row.getString("id"), row.getString("username"), row.getString("password_hash")),
                username.toLowerCase(Locale.ROOT));
        String hash = matches.isEmpty() ? dummyHash : matches.get(0).passwordHash();
        if (!passwords.matches(password, hash) || matches.isEmpty()) {
            throw new ApiException(HttpStatus.UNAUTHORIZED, "INVALID_CREDENTIALS", "用户名或密码错误");
        }
        var account = matches.get(0);
        return new AccountView(account.id(), account.username());
    }

    public AccountView byUsername(String username) {
        return jdbc.query("SELECT id, username FROM accounts WHERE username = ?",
                        (row, index) -> new AccountView(row.getString("id"), row.getString("username")), username)
                .stream().findFirst()
                .orElseThrow(() -> new ApiException(HttpStatus.UNAUTHORIZED, "UNAUTHENTICATED", "请重新登录"));
    }

    public record AccountView(String id, String username) { }
    private record AccountRecord(String id, String username, String passwordHash) { }
}
