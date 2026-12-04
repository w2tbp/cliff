package inspiration

import (
	"net/http"

	"cliff/internal/auth"
	"cliff/internal/httpx"
)

func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/inspirations", s.handleList)
	mux.HandleFunc("POST /api/v1/inspirations", s.handleCreate)
	mux.HandleFunc("PUT /api/v1/inspirations/{id}", s.handleUpdate)
	mux.HandleFunc("DELETE /api/v1/inspirations/{id}", s.handleDelete)
}

type input struct {
	Content string   `json:"content"`
	Tags    []string `json:"tags"`
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := s.List(r.Context(), ownerID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, items)
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body input
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := s.Create(r.Context(), ownerID, body.Content, body.Tags)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.Created(w, item)
}

func (s *Service) handleUpdate(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body input
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := s.Update(r.Context(), ownerID, r.PathValue("id"), body.Content, body.Tags)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, item)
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
