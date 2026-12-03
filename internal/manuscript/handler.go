package manuscript

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"cliff/internal/auth"
	"cliff/internal/httpx"
)

func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/books/{bookId}/import", s.handleImport)
	mux.HandleFunc("GET /api/v1/books/{bookId}/source", s.handleSource)
}

func (s *Service) handleImport(w http.ResponseWriter, r *http.Request) {
	bookID, err := s.ownedBook(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			httpx.Fail(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "请求内容过大")
			return
		}
		httpx.Fail(w, http.StatusBadRequest, "UPLOAD_FAILED", "文件读取失败，请重试")
		return
	}
	replace := false
	if value := r.FormValue("replace"); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			httpx.Fail(w, http.StatusBadRequest, "INVALID_INPUT", "replace 参数不正确")
			return
		}
		replace = parsed
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, "INVALID_INPUT", "请选择要导入的文件")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, "UPLOAD_FAILED", "文件读取失败，请重试")
		return
	}
	view, err := s.Import(r.Context(), bookID, header.Filename, data, r.FormValue("encoding"), replace)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, view)
}

func (s *Service) handleSource(w http.ResponseWriter, r *http.Request) {
	bookID, err := s.ownedBook(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := s.Source(r.Context(), bookID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, view)
}

func (s *Service) ownedBook(r *http.Request) (string, error) {
	account, ok := auth.AccountFromContext(r.Context())
	if !ok {
		return "", httpx.Unauthorized("UNAUTHENTICATED", "请先登录")
	}
	bookID := r.PathValue("bookId")
	if _, err := s.books.Get(r.Context(), account.ID, bookID); err != nil {
		return "", err
	}
	return bookID, nil
}
