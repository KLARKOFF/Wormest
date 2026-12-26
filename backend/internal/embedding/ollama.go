package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"
)

// пускай будет захардкоженно, может потом перенесу в .env например
const Model = "bge-m3:567m"

type Client struct {
	URL  string
	http http.Client
}

func New(url string) *Client {
	return &Client{URL: strings.TrimRight(url, "/"), http: http.Client{Timeout: 90 * time.Second}}
}

func (c *Client) Embed(ctx context.Context, texts []string) ([]string, error) {
	body, err := json.Marshal(map[string]any{"model": Model, "input": texts, "truncate": false})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/api/embed", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Ollama embed: HTTP %d", res.StatusCode)
	}
	var out struct {
		Embeddings [][]float32 `json:"embeddings"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return nil, err
	}
	if len(out.Embeddings) != len(texts) {
		return nil, fmt.Errorf("Ollama: unexpected vector count")
	}
	vectors := make([]string, len(texts))
	for i, v := range out.Embeddings {
		if len(v) != 1024 {
			return nil, fmt.Errorf("Ollama: expected 1024 dimensions, got %d", len(v))
		}
		norm := 0.0
		for _, x := range v {
			norm += float64(x) * float64(x)
		}
		if norm == 0 || math.IsNaN(norm) || math.IsInf(norm, 0) {
			return nil, fmt.Errorf("Ollama: invalid vector")
		}
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		vectors[i] = string(b)
	}
	return vectors, nil
}

// ChunkStep задаёт также смещение фрагмента при переходе из поиска.
const ChunkStep = 850

func Split(title, body string) []string {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if body == "" {
		if title == "" {
			return nil
		}
		return []string{title}
	}
	r := []rune(body)
	var parts []string
	for start := 0; start < len(r); start += ChunkStep {
		end := min(start+1000, len(r))
		parts = append(parts, strings.TrimSpace(title+"\n"+string(r[start:end])))
		if end == len(r) {
			break
		}
	}
	return parts
}
