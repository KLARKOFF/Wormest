package api

import (
	"net/http/httptest"
	"testing"

	"wormest/internal/store"
)

func TestSearchRequiresQueryAndKnownModes(t *testing.T) {
	for _, query := range []string{"q=test", "q=test&modes=", "q=test&modes=literal,unknown", "modes=semantic", "q=x&modes=literal&scope=unknown"} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/api/search?"+query, nil)
		new(Server).handleSearch(w, r, store.User{})
		if w.Code != 400 {
			t.Errorf("%s: HTTP %d", query, w.Code)
		}
	}
}
