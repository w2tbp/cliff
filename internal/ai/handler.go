package ai

import (
	"net/http"

	"cliff/internal/auth"
	"cliff/internal/httpx"
)

type testResult struct {
	OK        bool   `json:"ok"`
	ElapsedMS int64  `json:"elapsedMs"`
	Model     string `json:"model"`
}

func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/ai/settings", s.handleSettings)
	mux.HandleFunc("PUT /api/v1/ai/settings", s.handleSaveSettings)
	mux.HandleFunc("DELETE /api/v1/ai/key", s.handleClearKey)
	mux.HandleFunc("POST /api/v1/ai/test", s.handleTest)
	mux.HandleFunc("GET /api/v1/ai/models", s.handleModelOptions)
	mux.HandleFunc("POST /api/v1/ai/models", s.handleAddModelOption)
	mux.HandleFunc("DELETE /api/v1/ai/models/{model}", s.handleDeleteModelOption)
}

func (s *Service) handleModelOptions(w http.ResponseWriter, r *http.Request) {
	userID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	models, err := s.ModelOptions(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, ModelOptionsView{Models: models})
}

func (s *Service) handleAddModelOption(w http.ResponseWriter, r *http.Request) {
	userID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var input ModelOption
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	models, err := s.AddModelOption(r.Context(), userID, input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, ModelOptionsView{Models: models})
}

func (s *Service) handleDeleteModelOption(w http.ResponseWriter, r *http.Request) {
	userID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	models, err := s.DeleteModelOption(r.Context(), userID, r.PathValue("model"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, ModelOptionsView{Models: models})
}

func (s *Service) handleSettings(w http.ResponseWriter, r *http.Request) {
	userID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := s.Settings(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, view)
}

func (s *Service) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	userID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var input SettingsInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := s.SaveSettings(r.Context(), userID, input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, view)
}

func (s *Service) handleClearKey(w http.ResponseWriter, r *http.Request) {
	userID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := s.ClearKey(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, view)
}

func (s *Service) handleTest(w http.ResponseWriter, r *http.Request) {
	userID, err := accountID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	connection, err := s.Connection(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	reply, err := s.Chat(r.Context(), connection, "你是连接测试助手。", "请回复：ok", 8, false)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, testResult{OK: true, ElapsedMS: reply.ElapsedMS, Model: connection.Model})
}

func accountID(r *http.Request) (string, error) {
	account, ok := auth.AccountFromContext(r.Context())
	if !ok {
		return "", httpx.Unauthorized("UNAUTHENTICATED", "请先登录")
	}
	return account.ID, nil
}
