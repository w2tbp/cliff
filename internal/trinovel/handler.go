package trinovel

import (
	"net/http"

	"cliff/internal/auth"
	"cliff/internal/httpx"
)

func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/trinovel/ideas", s.handleDraw)
	mux.HandleFunc("GET /api/v1/trinovel/novels", s.handleList)
	mux.HandleFunc("POST /api/v1/trinovel/novels", s.handleCreate)
	mux.HandleFunc("PUT /api/v1/trinovel/novels/{id}", s.handleUpdate)
	mux.HandleFunc("DELETE /api/v1/trinovel/novels/{id}", s.handleDelete)
}

func (s *Service) handleDraw(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	idea, err := s.Draw(r.Context(), ownerID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, idea)
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	novels, err := s.List(r.Context(), ownerID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, novels)
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body createInput
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	novel, err := s.Create(r.Context(), ownerID, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.Created(w, novel)
}

func (s *Service) handleUpdate(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body updateInput
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	novel, err := s.Update(r.Context(), ownerID, r.PathValue("id"), body.Content)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, novel)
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
