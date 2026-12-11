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
	mux.HandleFunc("GET /api/v1/books/{bookId}/cleaning/preview", s.handleCleaningPreview)
	mux.HandleFunc("POST /api/v1/books/{bookId}/cleaning/apply", s.handleCleaningApply)
	mux.HandleFunc("POST /api/v1/books/{bookId}/split", s.handleSplit)
	mux.HandleFunc("GET /api/v1/books/{bookId}/chapters", s.handleListChapters)
	mux.HandleFunc("GET /api/v1/books/{bookId}/chapters/{chapterId}", s.handleChapterContent)
	mux.HandleFunc("PATCH /api/v1/books/{bookId}/chapters/{chapterId}", s.handleRenameChapter)
	mux.HandleFunc("POST /api/v1/books/{bookId}/chapters/merge", s.handleMergeChapters)
	mux.HandleFunc("POST /api/v1/books/{bookId}/chapters/{chapterId}/split", s.handleSplitChapter)
	mux.HandleFunc("DELETE /api/v1/books/{bookId}/chapters/{chapterId}", s.handleDeleteChapter)
	mux.HandleFunc("POST /api/v1/books/{bookId}/chapters/reorder", s.handleReorderChapters)
}

type cleaningApplyInput struct {
	Lines []int `json:"lines"`
}

type renameChapterInput struct {
	Title string `json:"title"`
}

type chapterIDsInput struct {
	IDs []string `json:"ids"`
}

type splitChapterInput struct {
	Offset int `json:"offset"`
}

type splitResult struct {
	Count    int       `json:"count"`
	Chapters []Chapter `json:"chapters"`
}

type cleaningApplyResult struct {
	Removed int        `json:"removed"`
	Source  SourceView `json:"source"`
}

func (s *Service) handleImport(w http.ResponseWriter, r *http.Request) {
	bookID, actorID, err := s.ownedBookWithActor(r)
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
	view, err := s.Import(r.Context(), actorID, bookID, header.Filename, data, r.FormValue("encoding"), replace)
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

func (s *Service) handleCleaningPreview(w http.ResponseWriter, r *http.Request) {
	bookID, err := s.ownedBook(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	preview, err := s.CleaningPreview(r.Context(), bookID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, preview)
}

func (s *Service) handleCleaningApply(w http.ResponseWriter, r *http.Request) {
	bookID, actorID, err := s.ownedBookWithActor(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var input cleaningApplyInput
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &input); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	removed, source, err := s.CleaningApply(r.Context(), actorID, bookID, input.Lines)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, cleaningApplyResult{Removed: removed, Source: source})
}

func (s *Service) handleSplit(w http.ResponseWriter, r *http.Request) {
	bookID, actorID, err := s.ownedBookWithActor(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	count, chapters, err := s.Split(r.Context(), actorID, bookID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, splitResult{Count: count, Chapters: chapters})
}

func (s *Service) handleListChapters(w http.ResponseWriter, r *http.Request) {
	bookID, err := s.ownedBook(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	chapters, err := s.ListChapters(r.Context(), bookID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, chapters)
}

func (s *Service) handleChapterContent(w http.ResponseWriter, r *http.Request) {
	bookID, err := s.ownedBook(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	content, err := s.ChapterContent(r.Context(), bookID, r.PathValue("chapterId"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, content)
}

func (s *Service) handleRenameChapter(w http.ResponseWriter, r *http.Request) {
	bookID, actorID, err := s.ownedBookWithActor(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var input renameChapterInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	chapter, err := s.RenameChapter(r.Context(), actorID, bookID, r.PathValue("chapterId"), input.Title)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, chapter)
}

func (s *Service) handleMergeChapters(w http.ResponseWriter, r *http.Request) {
	bookID, actorID, err := s.ownedBookWithActor(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var input chapterIDsInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	chapters, err := s.MergeChapters(r.Context(), actorID, bookID, input.IDs)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, chapters)
}

func (s *Service) handleSplitChapter(w http.ResponseWriter, r *http.Request) {
	bookID, actorID, err := s.ownedBookWithActor(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var input splitChapterInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	chapters, err := s.SplitChapter(r.Context(), actorID, bookID, r.PathValue("chapterId"), input.Offset)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, chapters)
}

func (s *Service) handleDeleteChapter(w http.ResponseWriter, r *http.Request) {
	bookID, actorID, err := s.ownedBookWithActor(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	chapters, err := s.DeleteChapter(r.Context(), actorID, bookID, r.PathValue("chapterId"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, chapters)
}

func (s *Service) handleReorderChapters(w http.ResponseWriter, r *http.Request) {
	bookID, actorID, err := s.ownedBookWithActor(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var input chapterIDsInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	chapters, err := s.ReorderChapters(r.Context(), actorID, bookID, input.IDs)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, chapters)
}

func (s *Service) ownedBook(r *http.Request) (string, error) {
	bookID, _, err := s.ownedBookWithActor(r)
	return bookID, err
}

func (s *Service) ownedBookWithActor(r *http.Request) (string, string, error) {
	account, ok := auth.AccountFromContext(r.Context())
	if !ok {
		return "", "", httpx.Unauthorized("UNAUTHENTICATED", "请先登录")
	}
	bookID := r.PathValue("bookId")
	if _, err := s.books.Get(r.Context(), account.ID, bookID); err != nil {
		return "", "", err
	}
	return bookID, account.ID, nil
}
