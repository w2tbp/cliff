// Package server 组装 HTTP 服务：/api/v1 路由、静态资源与 SPA 回退。
package server

import (
	"io/fs"
	"log"
	"net/http"
	"path"
	"strings"
	"time"

	"cliff/internal/ai"
	"cliff/internal/analysis"
	"cliff/internal/appdir"
	"cliff/internal/auth"
	"cliff/internal/book"
	"cliff/internal/config"
	"cliff/internal/httpx"
	"cliff/internal/inspiration"
	"cliff/internal/manuscript"
	"cliff/internal/store"
	"cliff/internal/storyboard"
	"cliff/internal/trinovel"
	"cliff/internal/webui"
)

type Server struct {
	cfg     config.Config
	db      *store.DB
	log     *log.Logger
	mux     *http.ServeMux
	assets  fs.FS
	auth    *auth.Service
	books   *book.Service
	ai      *ai.Service
	version string
	handler http.Handler
}

func New(cfg config.Config, dirs appdir.Dirs, db *store.DB, logger *log.Logger, version string) (*Server, error) {
	if version == "" {
		version = "dev"
	}
	authService, err := auth.New(cfg, db)
	if err != nil {
		return nil, err
	}
	bookService := book.New(db)
	manuscriptService := manuscript.New(db, bookService)
	aiService, err := ai.New(db, dirs.Private)
	if err != nil {
		return nil, err
	}
	analysisService := analysis.New(db, bookService, manuscriptService, aiService)
	storyboardService := storyboard.New(db, bookService, analysisService, aiService)
	inspirationService := inspiration.New(db)
	trinovelService := trinovel.New(db, inspirationService, aiService)
	s := &Server{
		cfg:     cfg,
		db:      db,
		log:     logger,
		mux:     http.NewServeMux(),
		assets:  webui.FS(),
		auth:    authService,
		books:   bookService,
		ai:      aiService,
		version: version,
	}
	s.routes(manuscriptService, analysisService, storyboardService, inspirationService, trinovelService)
	s.handler = authService.Wrap(s.mux)
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

func (s *Server) routes(manuscriptService *manuscript.Service, analysisService *analysis.Service,
	storyboardService *storyboard.Service, inspirationService *inspiration.Service,
	trinovelService *trinovel.Service) {
	s.mux.HandleFunc("GET /api/v1/health", s.health)
	s.auth.RegisterRoutes(s.mux)
	s.books.RegisterRoutes(s.mux)
	manuscriptService.RegisterRoutes(s.mux)
	s.ai.RegisterRoutes(s.mux)
	analysisService.RegisterRoutes(s.mux)
	storyboardService.RegisterRoutes(s.mux)
	inspirationService.RegisterRoutes(s.mux)
	trinovelService.RegisterRoutes(s.mux)
	s.mux.HandleFunc("GET /", s.spa)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, map[string]string{"status": "UP", "version": s.version})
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
