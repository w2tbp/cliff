package trinovel

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"cliff/internal/ai"
	"cliff/internal/httpx"
	"cliff/internal/inspiration"
	"cliff/internal/store"
)

type FragmentSource interface {
	Random(ctx context.Context, ownerID string) (*inspiration.Inspiration, error)
}

type AIClient interface {
	Connection(ctx context.Context, userID string) (ai.Connection, error)
	Chat(ctx context.Context, connection ai.Connection, system, user string, maxTokens int, jsonOutput bool) (ai.Reply, error)
}

type Service struct {
	repo      *repository
	fragments FragmentSource
	ai        AIClient
}

func New(db *store.DB, fragments FragmentSource, aiClient AIClient) *Service {
	return &Service{repo: &repository{db: db}, fragments: fragments, ai: aiClient}
}

func (s *Service) Draw(ctx context.Context, ownerID string) (Idea, error) {
	fragment, err := s.fragments.Random(ctx, ownerID)
	if err != nil {
		return Idea{}, err
	}
	connection, err := s.ai.Connection(ctx, ownerID)
	if err != nil {
		return Idea{}, err
	}
	idea, err := s.generateIdea(ctx, connection)
	if err != nil {
		return Idea{}, err
	}
	if fragment != nil {
		idea.Fragment = &Fragment{ID: fragment.ID, Content: fragment.Content}
	}
	return idea, nil
}

func (s *Service) generateIdea(ctx context.Context, connection ai.Connection) (Idea, error) {
	prompt := ideaPrompt()
	var lastProblems []string
	for attempt := 0; attempt <= maxRepairs; attempt++ {
		reply, err := s.ai.Chat(ctx, connection, systemPrompt(), prompt, maxIdeaTokens, true)
		if err != nil {
			return Idea{}, err
		}
		protagonist, words, problems := parseIdea(reply.Content)
		if len(problems) == 0 {
			return Idea{Protagonist: protagonist, Words: words}, nil
		}
		lastProblems = problems
		if attempt < maxRepairs {
			prompt = repairPrompt(reply.Content, problems)
		}
	}
	return Idea{}, httpx.New(http.StatusBadGateway, "TRINOVEL_INVALID",
		"出题结果校验失败："+strings.Join(lastProblems, "；"))
}

func parseIdea(raw string) (string, []string, []string) {
	var body struct {
		Protagonist string   `json:"protagonist"`
		Words       []string `json:"words"`
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		return "", nil, []string{"输出不是合法的 JSON 对象"}
	}
	return normalizeIdea(body.Protagonist, body.Words)
}

func (s *Service) List(ctx context.Context, ownerID string) ([]Novel, error) {
	return s.repo.listByOwner(ctx, ownerID)
}

func (s *Service) Create(ctx context.Context, ownerID string, in createInput) (Novel, error) {
	normalized, err := normalizeInput(in)
	if err != nil {
		return Novel{}, err
	}
	timestamp := formatTime()
	novel := Novel{
		ID:          uuid.NewString(),
		Protagonist: normalized.Protagonist,
		Words:       normalized.Words,
		Fragment:    normalized.Fragment,
		Content:     normalized.Content,
		CreatedAt:   timestamp,
		UpdatedAt:   timestamp,
	}
	if err := s.repo.insert(ctx, ownerID, novel); err != nil {
		return Novel{}, err
	}
	return novel, nil
}

func (s *Service) Get(ctx context.Context, ownerID, id string) (Novel, error) {
	novel, found, err := s.repo.find(ctx, ownerID, id)
	if err != nil {
		return Novel{}, err
	}
	if found {
		return novel, nil
	}
	exists, err := s.repo.exists(ctx, id)
	if err != nil {
		return Novel{}, err
	}
	if exists {
		return Novel{}, httpx.Forbidden("FORBIDDEN", "无权访问这篇三词小说")
	}
	return Novel{}, httpx.NotFound("NOT_FOUND", "三词小说不存在")
}

func (s *Service) Update(ctx context.Context, ownerID, id, content string) (Novel, error) {
	novel, err := s.Get(ctx, ownerID, id)
	if err != nil {
		return Novel{}, err
	}
	content, err = normalizeContent(content)
	if err != nil {
		return Novel{}, err
	}
	novel.Content = content
	novel.UpdatedAt = formatTime()
	updated, err := s.repo.updateContent(ctx, ownerID, novel.ID, novel.Content, novel.UpdatedAt)
	if err != nil {
		return Novel{}, err
	}
	if !updated {
		return Novel{}, httpx.NotFound("NOT_FOUND", "三词小说不存在")
	}
	return novel, nil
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
		return httpx.NotFound("NOT_FOUND", "三词小说不存在")
	}
	return nil
}

func formatTime() string {
	return time.Now().UTC().Format(time.RFC3339)
}
