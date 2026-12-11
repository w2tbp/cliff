package ai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"cliff/internal/httpx"
)

// ModelOption 是账号私有模型列表中的一项：模型名与其输入/输出单价。
type ModelOption struct {
	Model       string  `json:"model"`
	InputPrice  float64 `json:"inputPrice"`
	OutputPrice float64 `json:"outputPrice"`
}

type ModelOptionsView struct {
	Models []ModelOption `json:"models"`
}

func defaultModelOptions() []ModelOption {
	return []ModelOption{
		{Model: "deepseek-flash", InputPrice: 2, OutputPrice: 8},
		{Model: "deepseek-v4-pro", InputPrice: 9, OutputPrice: 27},
	}
}

// ModelOptions 返回账号的模型候选列表；从未维护过时返回内置默认项，清空后保持为空。
func (s *Service) ModelOptions(ctx context.Context, userID string) ([]ModelOption, error) {
	options, found, err := s.repo.findModelOptions(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !found {
		return defaultModelOptions(), nil
	}
	return options, nil
}

func (s *Service) AddModelOption(ctx context.Context, userID string, input ModelOption) ([]ModelOption, error) {
	model := strings.TrimSpace(input.Model)
	if model == "" || utf8.RuneCountInString(model) > 64 {
		return nil, httpx.BadRequest("INVALID_INPUT", "模型名需为 1–64 个字符")
	}
	if !validPrice(input.InputPrice) || !validPrice(input.OutputPrice) {
		return nil, httpx.BadRequest("INVALID_INPUT", "单价需在 0–10000 元/百万 token 之间")
	}
	options, err := s.ModelOptions(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, option := range options {
		if option.Model == model {
			return nil, httpx.Conflict("MODEL_EXISTS", "该模型已在列表中")
		}
	}
	options = append(options, ModelOption{Model: model, InputPrice: input.InputPrice, OutputPrice: input.OutputPrice})
	if err := s.repo.saveModelOptions(ctx, userID, options); err != nil {
		return nil, err
	}
	return options, nil
}

func (s *Service) DeleteModelOption(ctx context.Context, userID, model string) ([]ModelOption, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return nil, httpx.BadRequest("INVALID_INPUT", "模型名不能为空")
	}
	options, err := s.ModelOptions(ctx, userID)
	if err != nil {
		return nil, err
	}
	index := -1
	for i, option := range options {
		if option.Model == model {
			index = i
			break
		}
	}
	if index < 0 {
		return nil, httpx.NotFound("MODEL_NOT_FOUND", "模型不在列表中")
	}
	options = append(options[:index], options[index+1:]...)
	if err := s.repo.saveModelOptions(ctx, userID, options); err != nil {
		return nil, err
	}
	return options, nil
}

func (r *settingsRepository) findModelOptions(ctx context.Context, userID string) ([]ModelOption, bool, error) {
	var raw string
	err := r.db.QueryRowContext(ctx,
		"SELECT models_json FROM model_options WHERE user_id = $1", userID).Scan(&raw)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var options []ModelOption
	if err := json.Unmarshal([]byte(raw), &options); err != nil {
		return nil, false, err
	}
	return options, true, nil
}

func (r *settingsRepository) saveModelOptions(ctx context.Context, userID string, options []ModelOption) error {
	raw, err := json.Marshal(options)
	if err != nil {
		return err
	}
	timestamp := time.Now().UTC().Format(time.RFC3339)
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO model_options(user_id, models_json, updated_at, created_at, created_by, updated_by)
		VALUES($1, $2, $3, $3, $1, $1)
		ON CONFLICT(user_id) DO UPDATE SET models_json = excluded.models_json,
			updated_at = excluded.updated_at, updated_by = excluded.updated_by`,
		userID, string(raw), timestamp)
	return err
}
