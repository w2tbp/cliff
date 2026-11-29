package com.cliff.auth.infrastructure;

import java.util.Optional;
import org.springframework.dao.DataAccessException;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Repository;
import org.sqlite.SQLiteErrorCode;
import org.sqlite.SQLiteException;

@Repository
public class AccountRepository {
    private final JdbcTemplate jdbc;

    public AccountRepository(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    public long count() {
        return jdbc.queryForObject("SELECT COUNT(*) FROM accounts", Long.class);
    }

    public void insert(String id, String username, String passwordHash, String createdAt) {
        jdbc.update("INSERT INTO accounts(id, username, password_hash, created_at) VALUES (?, ?, ?, ?)",
                id, username, passwordHash, createdAt);
    }

    public Optional<AccountRow> findByUsername(String username) {
        return jdbc.query("SELECT id, username, password_hash FROM accounts WHERE username = ?",
                        (row, index) -> new AccountRow(row.getString("id"), row.getString("username"),
                                row.getString("password_hash")), username)
                .stream().findFirst();
    }

    public boolean isUniqueViolation(DataAccessException exception) {
        return exception.getMostSpecificCause() instanceof SQLiteException sqlite
                && sqlite.getResultCode() == SQLiteErrorCode.SQLITE_CONSTRAINT_UNIQUE;
    }

    public record AccountRow(String id, String username, String passwordHash) {
    }
}
