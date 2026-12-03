// Package book 实现书籍 CRUD、归属校验与彻底删除。
package book

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"cliff/internal/auth"
	"cliff/internal/httpx"
	"cliff/internal/store"
)

type Book struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Author    string `json:"author"`
	CreatedAt string `json:"createdAt"`
	Status    string `json:"status"`
}

type Service struct {
	repo     *repository
	textsDir string
}

func New(db *store.DB, textsDir string) *Service {
	return &Service{repo: &repository{db: db}, textsDir: textsDir}
}

func (s *Service) List(ctx context.Context, ownerID string) ([]Book, error) {
	return s.repo.listByOwner(ctx, ownerID)
}

func (s *Service) Create(ctx context.Context, ownerID, title, author string) (Book, error) {
	title = strings.TrimSpace(title)
	author = strings.TrimSpace(author)
	if title == "" || utf8.RuneCountInString(title) > 120 {
		return Book{}, httpx.BadRequest("INVALID_INPUT", "书名不能为空且不超过 120 字")
	}
	if utf8.RuneCountInString(author) > 80 {
		return Book{}, httpx.BadRequest("INVALID_INPUT", "作者不超过 80 字")
	}
	book := Book{
		ID:        uuid.NewString(),
		Title:     title,
		Author:    author,
		CreatedAt: formatTime(),
		Status:    "empty",
	}
	if err := s.repo.insert(ctx, ownerID, book); err != nil {
		return Book{}, err
	}
	return book, nil
}

func (s *Service) Get(ctx context.Context, ownerID, bookID string) (Book, error) {
	book, found, err := s.repo.findByOwner(ctx, ownerID, bookID)
	if err != nil {
		return Book{}, err
	}
	if found {
		return book, nil
	}
	exists, err := s.repo.exists(ctx, bookID)
	if err != nil {
		return Book{}, err
	}
	if exists {
		return Book{}, httpx.Forbidden("FORBIDDEN", "无权访问这本书")
	}
	return Book{}, httpx.NotFound("NOT_FOUND", "书籍不存在")
}

func (s *Service) Delete(ctx context.Context, ownerID, bookID string) error {
	if _, err := s.Get(ctx, ownerID, bookID); err != nil {
		return err
	}
	if err := s.repo.delete(ctx, bookID); err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(s.textsDir, bookID)); err != nil {
		return httpx.New(http.StatusInternalServerError, "BOOK_DELETE_FAILED", "书籍文件清理失败")
	}
	return nil
}

func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/books", s.handleList)
	mux.HandleFunc("POST /api/v1/books", s.handleCreate)
	mux.HandleFunc("GET /api/v1/books/{id}", s.handleGet)
	mux.HandleFunc("DELETE /api/v1/books/{id}", s.handleDelete)
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	books, err := s.List(r.Context(), ownerID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, books)
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var input struct {
		Title  string `json:"title"`
		Author string `json:"author"`
	}
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	book, err := s.Create(r.Context(), ownerID, input.Title, input.Author)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.Created(w, book)
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	book, err := s.Get(r.Context(), ownerID, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, book)
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := s.Delete(r.Context(), ownerID, r.PathValue("id")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func accountID(r *http.Request) (string, error) {
	account, ok := auth.AccountFromContext(r.Context())
	if !ok {
		return "", httpx.Unauthorized("UNAUTHENTICATED", "请先登录")
	}
	return account.ID, nil
}

func formatTime() string {
	return time.Now().UTC().Format(time.RFC3339)
}
