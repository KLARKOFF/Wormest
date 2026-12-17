package api

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"

	"wormest/internal/store"
)

const (
	maxMarkdownBytes = 512 << 10 // Даже после JSON-экранирования заметка помещается в редактор.
	maxDocumentBytes = 100 << 20
	epubMIME         = "application/epub+zip"
)

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request, u store.User) {
	name := r.URL.Query().Get("name")
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > 255 ||
		strings.ContainsAny(name, `/\`) || strings.ContainsFunc(name, unicode.IsControl) {
		writeError(w, http.StatusBadRequest, "Некорректное имя файла")
		return
	}
	if r.Header.Get("Content-Type") != "application/octet-stream" {
		writeError(w, http.StatusUnsupportedMediaType, "Ожидается содержимое файла")
		return
	}
	ext := filepath.Ext(name)
	switch strings.ToLower(ext) {
	case ".md", ".markdown":
		s.importMarkdown(w, r, u, strings.TrimSuffix(name, ext))
	case ".pdf", ".epub":
		s.importDocument(w, r, u, name, strings.ToLower(ext[1:]))
	default:
		writeError(w, http.StatusUnsupportedMediaType, "Поддерживаются только файлы MD, Markdown, PDF и EPUB")
	}
}

func (s *Server) importMarkdown(w http.ResponseWriter, r *http.Request, u store.User, title string) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxMarkdownBytes))
	if err != nil {
		importReadError(w, err, "Файл Markdown больше 512 КБ")
		return
	}
	if !utf8.Valid(body) || bytes.IndexFunc(body, func(r rune) bool {
		return r < ' ' && r != '\t' && r != '\n' && r != '\r'
	}) >= 0 {
		writeError(w, http.StatusBadRequest, "Заметка должна быть текстом в UTF-8")
		return
	}
	in := store.NoteInput{Title: title, Body: strings.TrimPrefix(string(body), "\uFEFF")}
	if !validNoteInput(w, &in) {
		return
	}
	note, err := s.store.CreateNote(r.Context(), u.ID, in)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, note)
}

func (s *Server) importDocument(w http.ResponseWriter, r *http.Request, u store.User, name, kind string) {
	file, err := os.CreateTemp(s.cfg.StorageDir, "document-*")
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	keep := false
	defer func() {
		_ = file.Close()
		if !keep {
			_ = os.Remove(file.Name())
		}
	}()

	hash := sha256.New()
	src := http.MaxBytesReader(w, r.Body, maxDocumentBytes)
	size, err := io.Copy(io.MultiWriter(file, hash), src)
	if err != nil {
		var fileErr *os.PathError
		if errors.As(err, &fileErr) {
			s.internalError(w, r, err)
		} else {
			importReadError(w, err, "Документ больше 100 МБ")
		}
		return
	}
	if !validDocument(file, size, kind) {
		writeError(w, http.StatusBadRequest, "Содержимое файла не соответствует формату "+strings.ToUpper(kind))
		return
	}
	if err := file.Sync(); err != nil {
		s.internalError(w, r, err)
		return
	}
	if err := file.Close(); err != nil {
		s.internalError(w, r, err)
		return
	}

	doc, err := s.store.CreateDocument(r.Context(), u.ID, name, kind, filepath.Base(file.Name()), size, hash.Sum(nil))
	if errors.Is(err, store.ErrDuplicateDocument) {
		writeError(w, http.StatusConflict, "Этот файл уже есть в документах")
		return
	}
	if err != nil {
		// При обрыве связи INSERT мог успеть завершиться. Сохраняем файл,
		// если база не подтвердила, что строка не была записана.
		var pgErr *pgconn.PgError
		keep = !pgconn.SafeToRetry(err) && !errors.As(err, &pgErr)
		s.internalError(w, r, err)
		return
	}
	keep = true
	writeJSON(w, http.StatusCreated, doc)
}

func importReadError(w http.ResponseWriter, err error, tooLarge string) {
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		writeError(w, http.StatusRequestEntityTooLarge, tooLarge)
		return
	}
	writeError(w, http.StatusBadRequest, "Не удалось прочитать загружаемый файл")
}

func validDocument(file io.ReaderAt, size int64, kind string) bool {
	if kind == "pdf" {
		var header [5]byte
		_, err := file.ReadAt(header[:], 0)
		return err == nil && string(header[:]) == "%PDF-"
	}
	book, err := zip.NewReader(file, size)
	if err != nil {
		return false
	}
	container, err := book.Open("META-INF/container.xml")
	if err != nil {
		return false
	}
	_ = container.Close()
	mimetype, err := book.Open("mimetype")
	if err != nil {
		return false
	}
	defer mimetype.Close()
	content, err := io.ReadAll(io.LimitReader(mimetype, int64(len(epubMIME)+1)))
	return err == nil && string(content) == epubMIME
}
