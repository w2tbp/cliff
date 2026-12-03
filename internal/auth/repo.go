package auth

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"cliff/internal/store"
)

type accountRow struct {
	ID           string
	Username     string
	PasswordHash string
}

type sessionRow struct {
	ID        string
	AccountID *string
	Username  string
	CSRFToken string
	ExpiresAt time.Time
}

type repository struct {
	db *store.DB
}

func (r *repository) countAccounts(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM accounts").Scan(&count)
	return count, err
}

func (r *repository) insertAccount(ctx context.Context, id, username, passwordHash string, createdAt time.Time) error {
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO accounts(id, username, password_hash, created_at) VALUES(?, ?, ?, ?)",
		id, username, passwordHash, formatTime(createdAt))
	return err
}

// insertFirstAccount 用单条语句保证"首个账号"判定与插入原子，避免并发注册绕过闸门。
func (r *repository) insertFirstAccount(ctx context.Context, id, username, passwordHash string, createdAt time.Time) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
		INSERT INTO accounts(id, username, password_hash, created_at)
		SELECT ?, ?, ?, ?
		WHERE NOT EXISTS (SELECT 1 FROM accounts)`,
		id, username, passwordHash, formatTime(createdAt))
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *repository) findAccountByUsername(ctx context.Context, username string) (accountRow, bool, error) {
	row := r.db.QueryRowContext(ctx,
		"SELECT id, username, password_hash FROM accounts WHERE username = ?", username)
	var account accountRow
	if err := row.Scan(&account.ID, &account.Username, &account.PasswordHash); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return accountRow{}, false, nil
		}
		return accountRow{}, false, err
	}
	return account, true, nil
}

func (r *repository) insertSession(ctx context.Context, id string, accountID *string, csrfToken string, createdAt, expiresAt time.Time) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO sessions(id, account_id, csrf_token, created_at, expires_at)
		VALUES(?, ?, ?, ?, ?)`,
		id, accountID, csrfToken, formatTime(createdAt), formatTime(expiresAt))
	return err
}

func (r *repository) findSession(ctx context.Context, id string) (sessionRow, bool, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT s.id, s.account_id, s.csrf_token, s.expires_at, COALESCE(a.username, '')
		FROM sessions s
		LEFT JOIN accounts a ON a.id = s.account_id
		WHERE s.id = ?`, id)
	var session sessionRow
	var accountID sql.NullString
	var expiresAt string
	if err := row.Scan(&session.ID, &accountID, &session.CSRFToken, &expiresAt, &session.Username); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return sessionRow{}, false, nil
		}
		return sessionRow{}, false, err
	}
	if accountID.Valid {
		value := accountID.String
		session.AccountID = &value
	}
	parsed, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil {
		return sessionRow{}, false, err
	}
	session.ExpiresAt = parsed
	return session, true, nil
}

func (r *repository) deleteSession(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM sessions WHERE id = ?", id)
	return err
}

func (r *repository) deleteExpiredSessions(ctx context.Context, now time.Time) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", formatTime(now))
	return err
}

func formatTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339)
}

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(strings.ToUpper(err.Error()), "UNIQUE CONSTRAINT")
}
