package storyboard

import (
	"net/http"

	"cliff/internal/auth"
	"cliff/internal/httpx"
)

func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/books/{bookId}/storyboard", s.handleView)
	mux.HandleFunc("POST /api/v1/books/{bookId}/storyboard/estimate", s.handleEstimate)
	mux.HandleFunc("POST /api/v1/books/{bookId}/storyboard/start", s.handleStart)
	mux.HandleFunc("POST /api/v1/books/{bookId}/storyboard/{taskId}/cancel", s.handleCancel)
	mux.HandleFunc("POST /api/v1/books/{bookId}/storyboard/{taskId}/retry", s.handleRetry)
	mux.HandleFunc("PUT /api/v1/books/{bookId}/storyboard/edit", s.handleEdit)
	mux.HandleFunc("DELETE /api/v1/books/{bookId}/storyboard/edit", s.handleDeleteEdit)
}

func (s *Service) handleView(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := s.View(r.Context(), ownerID, r.PathValue("bookId"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, view)
}

func (s *Service) handleEstimate(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	estimate, err := s.Estimate(r.Context(), ownerID, r.PathValue("bookId"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, estimate)
}

func (s *Service) handleStart(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var input struct {
		Budget   *float64 `json:"budget"`
		Feedback string   `json:"feedback"`
	}
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	task, err := s.Start(r.Context(), ownerID, r.PathValue("bookId"), input.Budget, input.Feedback)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, task)
}

func (s *Service) handleCancel(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	task, err := s.Cancel(r.Context(), ownerID, r.PathValue("bookId"), r.PathValue("taskId"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, task)
}

func (s *Service) handleRetry(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var input struct {
		Feedback string `json:"feedback"`
	}
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &input); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	task, err := s.Retry(r.Context(), ownerID, r.PathValue("bookId"), r.PathValue("taskId"), input.Feedback)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, task)
}

func (s *Service) handleEdit(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var input EditInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := s.Edit(r.Context(), ownerID, r.PathValue("bookId"), input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, view)
}

func (s *Service) handleDeleteEdit(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := s.DeleteEdit(r.Context(), ownerID, r.PathValue("bookId"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, view)
}

func accountID(r *http.Request) (string, error) {
	account, ok := auth.AccountFromContext(r.Context())
	if !ok {
		return "", httpx.Unauthorized("UNAUTHENTICATED", "请先登录")
	}
	return account.ID, nil
}
