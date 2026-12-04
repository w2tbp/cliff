// Package auth 实现账号、会话、CSRF、注册闸门、登录限流与关键请求体传输加密。
package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"cliff/internal/config"
	"cliff/internal/httpx"
	"cliff/internal/store"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{3,32}$`)

type Account struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

type Service struct {
	cfg       config.Config
	repo      *repository
	crypto    *transportCrypto
	limiter   *limiter
	dummyHash string
}

func New(cfg config.Config, db *store.DB) (*Service, error) {
	crypto, err := newTransportCrypto(cfg.TransportEncryption)
	if err != nil {
		return nil, err
	}
	dummySeed, err := randomToken()
	if err != nil {
		return nil, err
	}
	dummyHash, err := HashPassword(dummySeed)
	if err != nil {
		return nil, err
	}
	return &Service{
		cfg:       cfg,
		repo:      &repository{db: db},
		crypto:    crypto,
		limiter:   newLimiter(10 * time.Minute),
		dummyHash: dummyHash,
	}, nil
}

func (s *Service) RegistrationAllowed(ctx context.Context) (bool, error) {
	if s.cfg.RegistrationOpen {
		return true, nil
	}
	count, err := s.repo.countAccounts(ctx)
	if err != nil {
		return false, err
	}
	return count == 0, nil
}

func (s *Service) Register(ctx context.Context, username, password string) (Account, error) {
	if err := validateCredentials(username, password); err != nil {
		return Account{}, err
	}
	if !s.cfg.RegistrationOpen {
		allowed, err := s.RegistrationAllowed(ctx)
		if err != nil {
			return Account{}, err
		}
		if !allowed {
			return Account{}, httpx.Forbidden("REGISTRATION_CLOSED", "注册已关闭，请使用已有账号登录")
		}
	}
	normalized := strings.ToLower(username)
	passwordHash, err := HashPassword(password)
	if err != nil {
		return Account{}, err
	}
	id := uuid.NewString()
	if s.cfg.RegistrationOpen {
		err = s.repo.insertAccount(ctx, id, normalized, passwordHash, time.Now())
	} else {
		var inserted bool
		inserted, err = s.repo.insertFirstAccount(ctx, id, normalized, passwordHash, time.Now())
		if err == nil && !inserted {
			return Account{}, httpx.Forbidden("REGISTRATION_CLOSED", "注册已关闭，请使用已有账号登录")
		}
	}
	if err != nil {
		if store.IsUniqueViolation(err) {
			return Account{}, httpx.Conflict("USERNAME_EXISTS", "该用户名已被使用")
		}
		return Account{}, err
	}
	return Account{ID: id, Username: normalized}, nil
}

func (s *Service) Authenticate(ctx context.Context, username, password string) (Account, error) {
	if err := validateCredentials(username, password); err != nil {
		return Account{}, err
	}
	account, found, err := s.repo.findAccountByUsername(ctx, strings.ToLower(username))
	if err != nil {
		return Account{}, err
	}
	passwordHash := s.dummyHash
	if found {
		passwordHash = account.PasswordHash
	}
	valid := VerifyPassword(password, passwordHash)
	if !valid || !found {
		return Account{}, httpx.Unauthorized("INVALID_CREDENTIALS", "用户名或密码错误")
	}
	return Account{ID: account.ID, Username: account.Username}, nil
}

func (s *Service) CreateSession(ctx context.Context, accountID *string) (sessionRow, error) {
	now := time.Now()
	if err := s.repo.deleteExpiredSessions(ctx, now); err != nil {
		return sessionRow{}, err
	}
	id, err := randomToken()
	if err != nil {
		return sessionRow{}, err
	}
	csrfToken, err := randomToken()
	if err != nil {
		return sessionRow{}, err
	}
	expiresAt := now.Add(s.cfg.SessionTTL)
	if err := s.repo.insertSession(ctx, id, accountID, csrfToken, now, expiresAt); err != nil {
		return sessionRow{}, err
	}
	return sessionRow{
		ID:        id,
		AccountID: accountID,
		CSRFToken: csrfToken,
		ExpiresAt: expiresAt,
	}, nil
}

func (s *Service) Session(ctx context.Context, id string) (sessionRow, bool, error) {
	session, found, err := s.repo.findSession(ctx, id)
	if err != nil || !found {
		return sessionRow{}, false, err
	}
	if !session.ExpiresAt.After(time.Now()) {
		_ = s.repo.deleteSession(ctx, id)
		return sessionRow{}, false, nil
	}
	return session, true, nil
}

func (s *Service) DestroySession(ctx context.Context, id string) error {
	return s.repo.deleteSession(ctx, id)
}

func validateCredentials(username, password string) error {
	if !usernamePattern.MatchString(username) {
		return httpx.BadRequest("INVALID_INPUT", "用户名需为 3–32 位字母、数字或下划线")
	}
	if length := utf8.RuneCountInString(password); length < 8 || length > 128 {
		return httpx.BadRequest("INVALID_INPUT", "密码长度需为 8–128 位")
	}
	return nil
}

func randomToken() (string, error) {
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}
