package analysis

import (
	"net/http"

	"cliff/internal/auth"
	"cliff/internal/httpx"
)

func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/books/{bookId}/analysis", s.handleOverview)
	mux.HandleFunc("POST /api/v1/books/{bookId}/analysis/estimate", s.handleEstimate)
	mux.HandleFunc("POST /api/v1/books/{bookId}/analysis/start", s.handleStart)
	mux.HandleFunc("POST /api/v1/books/{bookId}/analysis/{taskId}/cancel", s.handleCancel)
	mux.HandleFunc("POST /api/v1/books/{bookId}/analysis/{taskId}/retry", s.handleRetry)
	mux.HandleFunc("POST /api/v1/books/{bookId}/analysis/chapters/{chapterId}/rerun", s.handleRerun)
	mux.HandleFunc("GET /api/v1/books/{bookId}/analysis/scenes", s.handleScenes)
	mux.HandleFunc("GET /api/v1/books/{bookId}/analysis/scenes/{sceneId}", s.handleScene)
	mux.HandleFunc("PUT /api/v1/books/{bookId}/analysis/scenes/{sceneId}/edit", s.handleUpdateEdit)
	mux.HandleFunc("DELETE /api/v1/books/{bookId}/analysis/scenes/{sceneId}/edit", s.handleDeleteEdit)
}

func (s *Service) handleOverview(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	overview, err := s.Overview(r.Context(), ownerID, r.PathValue("bookId"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, overview)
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
		Budget *float64 `json:"budget"`
	}
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	task, err := s.Start(r.Context(), ownerID, r.PathValue("bookId"), input.Budget)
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
	task, err := s.Retry(r.Context(), ownerID, r.PathValue("bookId"), r.PathValue("taskId"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, task)
}

func (s *Service) handleRerun(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var input struct {
		Feedback string `json:"feedback"`
	}
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	task, err := s.RerunChapter(r.Context(), ownerID, r.PathValue("bookId"),
		r.PathValue("chapterId"), input.Feedback)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, task)
}

func (s *Service) handleScenes(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if _, err := s.books.Get(r.Context(), ownerID, r.PathValue("bookId")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	catalog, err := s.Scenes(r.Context(), r.PathValue("bookId"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, catalog)
}

func (s *Service) handleScene(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if _, err := s.books.Get(r.Context(), ownerID, r.PathValue("bookId")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	scene, err := s.Scene(r.Context(), r.PathValue("bookId"), r.PathValue("sceneId"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, scene)
}

func (s *Service) handleUpdateEdit(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if _, err := s.books.Get(r.Context(), ownerID, r.PathValue("bookId")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	var input struct {
		BaseSourceSHA string          `json:"baseSourceSha"`
		Overrides     *SceneOverrides `json:"overrides"`
	}
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if input.Overrides == nil {
		httpx.WriteError(w, httpx.BadRequest("INVALID_INPUT", "缺少场景校正内容"))
		return
	}
	scene, err := s.UpdateSceneEdit(r.Context(), ownerID, r.PathValue("bookId"), r.PathValue("sceneId"),
		input.BaseSourceSHA, *input.Overrides)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, scene)
}

func (s *Service) handleDeleteEdit(w http.ResponseWriter, r *http.Request) {
	ownerID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if _, err := s.books.Get(r.Context(), ownerID, r.PathValue("bookId")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	scene, err := s.DeleteSceneEdit(r.Context(), r.PathValue("bookId"), r.PathValue("sceneId"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, scene)
}

func accountID(r *http.Request) (string, error) {
	account, ok := auth.AccountFromContext(r.Context())
	if !ok {
		return "", httpx.Unauthorized("UNAUTHENTICATED", "请先登录")
	}
	return account.ID, nil
}
