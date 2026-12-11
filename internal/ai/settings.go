// Package ai 实现 BYOK 模型设置、Key 加密存储、SSRF 端点守卫与 DeepSeek 客户端。
package ai

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"cliff/internal/httpx"
	"cliff/internal/store"
)

const (
	DefaultBaseURL     = "https://api.deepseek.com"
	DefaultModel       = "deepseek-flash"
	DefaultInputPrice  = 2.0
	DefaultOutputPrice = 8.0
)

type ModelSettingsView struct {
	BaseURL     string  `json:"baseUrl"`
	Model       string  `json:"model"`
	InputPrice  float64 `json:"inputPrice"`
	OutputPrice float64 `json:"outputPrice"`
	HasKey      bool    `json:"hasKey"`
	UpdatedAt   *string `json:"updatedAt"`
}

// SettingsInput 是保存模型设置的请求体；apiKey 为 null 或缺省时保留已存 Key。
type SettingsInput struct {
	BaseURL     string  `json:"baseUrl"`
	Model       string  `json:"model"`
	InputPrice  float64 `json:"inputPrice"`
	OutputPrice float64 `json:"outputPrice"`
	APIKey      *string `json:"apiKey"`
}

type Endpoint struct {
	BaseURL     string
	Model       string
	InputPrice  float64
	OutputPrice float64
}

// Connection 含解密后的 Key；apiKey 不导出，避免被意外序列化或记录。
type Connection struct {
	Endpoint
	apiKey string
}

func (c Connection) APIKey() string {
	return c.apiKey
}

type settingsRow struct {
	UserID      string
	BaseURL     string
	Model       string
	InputPrice  float64
	OutputPrice float64
	Cipher      []byte
	Nonce       []byte
	UpdatedAt   string
}

type Service struct {
	repo   *settingsRepository
	vault  *keyVault
	guard  *EndpointGuard
	client *Client
}

func New(db *store.DB, privateDir string) (*Service, error) {
	return newService(db, filepath.Join(privateDir, "model.key"), NewEndpointGuard())
}

func newService(db *store.DB, keyPath string, guard *EndpointGuard) (*Service, error) {
	vault, err := newKeyVault(keyPath)
	if err != nil {
		return nil, err
	}
	return &Service{
		repo:   &settingsRepository{db: db},
		vault:  vault,
		guard:  guard,
		client: newClient(guard),
	}, nil
}

func (s *Service) Settings(ctx context.Context, userID string) (ModelSettingsView, error) {
	row, found, err := s.repo.findByUser(ctx, userID)
	if err != nil {
		return ModelSettingsView{}, err
	}
	if !found {
		return defaultView(), nil
	}
	return toSettingsView(row), nil
}

func (s *Service) SaveSettings(ctx context.Context, userID string, input SettingsInput) (ModelSettingsView, error) {
	baseURL, err := s.validateInput(ctx, input)
	if err != nil {
		return ModelSettingsView{}, err
	}
	existing, found, err := s.repo.findByUser(ctx, userID)
	if err != nil {
		return ModelSettingsView{}, err
	}
	var cipher, nonce []byte
	if input.APIKey != nil && strings.TrimSpace(*input.APIKey) != "" {
		encrypted, err := s.vault.encrypt(strings.TrimSpace(*input.APIKey))
		if err != nil {
			return ModelSettingsView{}, httpx.New(http.StatusInternalServerError, "MODEL_KEY_STORE_FAILED", "API Key 加密失败")
		}
		cipher, nonce = encrypted.ciphertext, encrypted.nonce
	} else if found {
		cipher, nonce = existing.Cipher, existing.Nonce
	}
	row := settingsRow{
		UserID:      userID,
		BaseURL:     baseURL,
		Model:       strings.TrimSpace(input.Model),
		InputPrice:  input.InputPrice,
		OutputPrice: input.OutputPrice,
		Cipher:      cipher,
		Nonce:       nonce,
		UpdatedAt:   time.Now().UTC().Format(time.RFC3339),
	}
	if err := s.repo.upsert(ctx, row); err != nil {
		return ModelSettingsView{}, err
	}
	return toSettingsView(row), nil
}

func (s *Service) ClearKey(ctx context.Context, userID string) (ModelSettingsView, error) {
	if err := s.repo.clearKey(ctx, userID, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return ModelSettingsView{}, err
	}
	return s.Settings(ctx, userID)
}

func (s *Service) Connection(ctx context.Context, userID string) (Connection, error) {
	row, found, err := s.repo.findByUser(ctx, userID)
	if err != nil {
		return Connection{}, err
	}
	if !found || len(row.Cipher) == 0 || len(row.Nonce) == 0 {
		return Connection{}, httpx.BadRequest("NO_MODEL_KEY", "请先在模型设置中填写 API Key")
	}
	apiKey, err := s.vault.decrypt(row.Cipher, row.Nonce)
	if err != nil {
		return Connection{}, httpx.New(http.StatusInternalServerError, "MODEL_KEY_INVALID", "模型 Key 解密失败，请重新填写")
	}
	return Connection{
		Endpoint: Endpoint{
			BaseURL:     row.BaseURL,
			Model:       row.Model,
			InputPrice:  row.InputPrice,
			OutputPrice: row.OutputPrice,
		},
		apiKey: apiKey,
	}, nil
}

func (s *Service) Chat(ctx context.Context, connection Connection, system, user string, maxTokens int, jsonOutput bool) (Reply, error) {
	return s.client.Chat(ctx, connection.Endpoint, connection.APIKey(), system, user, maxTokens, jsonOutput)
}

func (s *Service) validateInput(ctx context.Context, input SettingsInput) (string, error) {
	rawURL := strings.TrimSpace(input.BaseURL)
	if rawURL == "" || utf8.RuneCountInString(rawURL) > 300 {
		return "", httpx.BadRequest("INVALID_INPUT", "Base URL 需为 1–300 个字符")
	}
	parsed, err := s.guard.Validate(ctx, rawURL)
	if err != nil {
		var businessError *httpx.Error
		if errors.As(err, &businessError) {
			return "", businessError
		}
		return "", httpx.BadRequest("INVALID_BASE_URL", "Base URL 格式不正确")
	}
	if strings.TrimSpace(input.Model) == "" || utf8.RuneCountInString(strings.TrimSpace(input.Model)) > 64 {
		return "", httpx.BadRequest("INVALID_INPUT", "模型名需为 1–64 个字符")
	}
	if !validPrice(input.InputPrice) || !validPrice(input.OutputPrice) {
		return "", httpx.BadRequest("INVALID_INPUT", "单价需在 0–10000 元/百万 token 之间")
	}
	if input.APIKey != nil {
		trimmed := strings.TrimSpace(*input.APIKey)
		if utf8.RuneCountInString(trimmed) > 200 {
			return "", httpx.BadRequest("INVALID_INPUT", "API Key 过长")
		}
	}
	return canonicalBaseURL(parsed), nil
}

func validPrice(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0 && value <= 10000
}

func canonicalBaseURL(parsed *url.URL) string {
	return strings.TrimRight(parsed.String(), "/")
}

func defaultView() ModelSettingsView {
	return ModelSettingsView{
		BaseURL:     DefaultBaseURL,
		Model:       DefaultModel,
		InputPrice:  DefaultInputPrice,
		OutputPrice: DefaultOutputPrice,
	}
}

func toSettingsView(row settingsRow) ModelSettingsView {
	updated := row.UpdatedAt
	return ModelSettingsView{
		BaseURL:     row.BaseURL,
		Model:       row.Model,
		InputPrice:  row.InputPrice,
		OutputPrice: row.OutputPrice,
		HasKey:      len(row.Cipher) > 0 && len(row.Nonce) > 0,
		UpdatedAt:   &updated,
	}
}

type settingsRepository struct {
	db *store.DB
}

func (r *settingsRepository) findByUser(ctx context.Context, userID string) (settingsRow, bool, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT user_id, base_url, model, input_price, output_price, key_cipher, key_nonce, updated_at
		FROM model_settings WHERE user_id = $1`, userID)
	var settings settingsRow
	err := row.Scan(&settings.UserID, &settings.BaseURL, &settings.Model, &settings.InputPrice,
		&settings.OutputPrice, &settings.Cipher, &settings.Nonce, &settings.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return settingsRow{}, false, nil
		}
		return settingsRow{}, false, err
	}
	return settings, true, nil
}

func (r *settingsRepository) upsert(ctx context.Context, row settingsRow) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO model_settings(user_id, base_url, model, input_price, output_price, key_cipher, key_nonce,
			updated_at, created_at, created_by, updated_by)
		VALUES($1, $2, $3, $4, $5, $6, $7, $8, $8, $1, $1)
		ON CONFLICT(user_id) DO UPDATE SET base_url = excluded.base_url, model = excluded.model,
			input_price = excluded.input_price, output_price = excluded.output_price,
			key_cipher = excluded.key_cipher, key_nonce = excluded.key_nonce,
			updated_at = excluded.updated_at, updated_by = excluded.updated_by`,
		row.UserID, row.BaseURL, row.Model, row.InputPrice, row.OutputPrice, row.Cipher, row.Nonce, row.UpdatedAt)
	return err
}

func (r *settingsRepository) clearKey(ctx context.Context, userID, updatedAt string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE model_settings SET key_cipher = NULL, key_nonce = NULL, updated_at = $1, updated_by = $2
		WHERE user_id = $3`,
		updatedAt, userID, userID)
	return err
}
