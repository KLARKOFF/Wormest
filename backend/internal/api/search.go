package api

import (
	"net/http"
	"strings"

	"wormest/internal/store"
)

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request, u store.User) {
	query, ok := searchQuery(w, r)
	if !ok {
		return
	}
	if query == "" {
		writeError(w, 400, "Введите поисковый запрос")
		return
	}
	params := r.URL.Query()
	scope := params.Get("scope")
	if scope != "" && scope != "notes" && scope != "documents" {
		writeError(w, 400, "Неизвестный раздел")
		return
	}
	var modes store.SearchModes
	for _, mode := range strings.Split(params.Get("modes"), ",") {
		switch mode {
		case "literal":
			modes.Literal = true
		case "fulltext":
			modes.Fulltext = true
		case "semantic":
			modes.Semantic = true
		default:
			writeError(w, 400, "Выберите хотя бы один допустимый режим поиска")
			return
		}
	}
	tag := strings.ToLower(strings.TrimSpace(params.Get("tag")))
	results, err := s.store.Search(r.Context(), u.ID, query, scope, tag, modes)
	if err != nil {
		if r.Context().Err() == nil {
			s.internalError(w, r, err)
		}
		return
	}
	writeJSON(w, http.StatusOK, results)
}
