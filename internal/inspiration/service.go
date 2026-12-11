package inspiration

import (
	"context"
	"time"

	"github.com/google/uuid"

	"cliff/internal/httpx"
	"cliff/internal/store"
)

type Service struct {
	repo *repository
}

func New(db *store.DB) *Service {
	return &Service{repo: &repository{db: db}}
}

func (s *Service) List(ctx context.Context, ownerID string) ([]Inspiration, error) {
	return s.repo.listByOwner(ctx, ownerID)
}

// Random 随机取一条本人灵感碎片；没有碎片时返回 nil。
func (s *Service) Random(ctx context.Context, ownerID string) (*Inspiration, error) {
	return s.repo.randomByOwner(ctx, ownerID)
}

func (s *Service) Create(ctx context.Context, ownerID, content string, tags []string) (Inspiration, error) {
	content, tags, err := normalizeInput(content, tags)
	if err != nil {
		return Inspiration{}, err
	}
	timestamp := formatTime()
	item := Inspiration{
		ID:        uuid.NewString(),
		Content:   content,
		Tags:      tags,
		CreatedAt: timestamp,
		UpdatedAt: timestamp,
	}
	if err := s.repo.insert(ctx, ownerID, item); err != nil {
		return Inspiration{}, err
	}
	return item, nil
}

func (s *Service) Get(ctx context.Context, ownerID, id string) (Inspiration, error) {
	item, found, err := s.repo.find(ctx, ownerID, id)
	if err != nil {
		return Inspiration{}, err
	}
	if found {
		return item, nil
	}
	exists, err := s.repo.exists(ctx, id)
	if err != nil {
		return Inspiration{}, err
	}
	if exists {
		return Inspiration{}, httpx.Forbidden("FORBIDDEN", "无权访问这条灵感碎片")
	}
	return Inspiration{}, httpx.NotFound("NOT_FOUND", "灵感碎片不存在")
}

func (s *Service) Update(ctx context.Context, ownerID, id, content string, tags []string) (Inspiration, error) {
	item, err := s.Get(ctx, ownerID, id)
	if err != nil {
		return Inspiration{}, err
	}
	content, tags, err = normalizeInput(content, tags)
	if err != nil {
		return Inspiration{}, err
	}
	item.Content = content
	item.Tags = tags
	item.UpdatedAt = formatTime()
	updated, err := s.repo.update(ctx, ownerID, item)
	if err != nil {
		return Inspiration{}, err
	}
	if !updated {
		return Inspiration{}, httpx.NotFound("NOT_FOUND", "灵感碎片不存在")
	}
	return item, nil
}

func (s *Service) Delete(ctx context.Context, ownerID, id string) error {
	if _, err := s.Get(ctx, ownerID, id); err != nil {
		return err
	}
	deleted, err := s.repo.delete(ctx, ownerID, id)
	if err != nil {
		return err
	}
	if !deleted {
		return httpx.NotFound("NOT_FOUND", "灵感碎片不存在")
	}
	return nil
}

func formatTime() string {
	return time.Now().UTC().Format(time.RFC3339)
}
