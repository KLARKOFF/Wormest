package api

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"

	"wormest/internal/store"
)

func (s *Server) handleListDocuments(w http.ResponseWriter, r *http.Request, u store.User) {
	query, ok := searchQuery(w, r)
	if !ok {
		return
	}
	var documents []store.Document
	var err error
	if query == "" {
		documents, err = s.store.ListDocuments(r.Context(), u.ID)
	} else {
		documents, err = s.store.SearchDocuments(r.Context(), u.ID, query)
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, documents)
}

func (s *Server) handleDownloadDocument(w http.ResponseWriter, r *http.Request, u store.User) {
	id := r.PathValue("id")
	if !store.ValidID(id) {
		writeError(w, http.StatusNotFound, "Документ не найден")
		return
	}
	doc, path, err := s.store.GetDocumentFile(r.Context(), u.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Документ не найден")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	file, err := os.OpenInRoot(s.cfg.StorageDir, path)
	if errors.Is(err, os.ErrNotExist) {
		writeError(w, http.StatusNotFound, "Файл документа не найден")
		return
	}
	if err != nil {
		s.internalError(w, r, fmt.Errorf("открытие файла документа %s: %w", id, err))
		return
	}
	defer file.Close()

	contentType := "application/pdf"
	if doc.Kind == "epub" {
		contentType = "application/epub+zip"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": doc.Title}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, doc.Title, doc.CreatedAt, file)
}
