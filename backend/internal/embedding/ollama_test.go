package embedding

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbed(t *testing.T) {
	for _, size := range []int{1024, 3} {
		t.Run(map[bool]string{true: "valid", false: "invalid"}[size == 1024], func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Model    string
					Input    []string
					Truncate bool
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil || r.URL.Path != "/api/embed" || req.Model != Model || len(req.Input) != 1 || req.Truncate {
					t.Error("unexpected request")
				}
				v := make([]float32, size)
				v[0] = 1
				json.NewEncoder(w).Encode(map[string]any{"embeddings": [][]float32{v}})
			}))
			defer server.Close()
			out, err := New(server.URL).Embed(context.Background(), []string{"заметка"})
			if size == 1024 {
				if err != nil || len(out) != 1 {
					t.Fatalf("unexpected result %v", err)
				}
			} else if err == nil {
				t.Fatal("wrong vector size accepted")
			}
		})
	}
}

func TestSplit(t *testing.T) {
	body := strings.Repeat("я", 1851)
	parts := Split("Заголовок", body)
	if len(parts) != 3 || !strings.HasPrefix(parts[2], "Заголовок\n") || len([]rune(strings.TrimPrefix(parts[2], "Заголовок\n"))) != 151 {
		t.Fatalf("unexpected split: %d chunks", len(parts))
	}
	if len(Split("", " ")) != 0 || len(Split("title", "")) != 1 {
		t.Fatal("empty or title-only note")
	}
}
