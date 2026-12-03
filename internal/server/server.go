// Package server 组装 HTTP 服务：/api/v1 路由、静态资源与 SPA 回退。
package server

import (
	"io/fs"
	"log"
	"net/http"
	"path"
	"strings"
	"time"

	"cliff/internal/auth"
	"cliff/internal/config"
	"cliff/internal/httpx"
	"cliff/internal/store"
	"cliff/internal/webui"
)

type Server struct {
	cfg     config.Config
	db      *store.DB
	log     *log.Logger
	mux     *http.ServeMux
	assets  fs.FS
	auth    *auth.Service
	handler http.Handler
}

func New(cfg config.Config, db *store.DB, logger *log.Logger) (*Server, error) {
	authService, err := auth.New(cfg, db)
	if err != nil {
		return nil, err
	}
	s := &Server{
		cfg:    cfg,
		db:     db,
		log:    logger,
		mux:    http.NewServeMux(),
		assets: webui.FS(),
		auth:   authService,
	}
	s.routes()
	s.handler = authService.Wrap(s.mux)
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/v1/health", s.health)
	s.auth.RegisterRoutes(s.mux)
	s.mux.HandleFunc("GET /", s.spa)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, map[string]string{"status": "UP"})
}

// spa 服务嵌入的前端产物；未命中的非 API GET 路径回退到 index.html（history 路由）。
func (s *Server) spa(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		httpx.Fail(w, http.StatusNotFound, "NOT_FOUND", "接口不存在")
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name != "" {
		if f, err := s.assets.Open(name); err == nil {
			st, statErr := f.Stat()
			f.Close()
			if statErr == nil && !st.IsDir() {
				w.Header().Set("Cache-Control", "no-cache")
				http.ServeFileFS(w, r, s.assets, name)
				return
			}
		}
	}
	data, err := fs.ReadFile(s.assets, "index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "index.html", time.Time{}, strings.NewReader(string(data)))
}
