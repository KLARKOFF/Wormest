package api

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"wormest/internal/config"
	"wormest/internal/store"
)

func TestImportRejectsInvalidFiles(t *testing.T) {
	dir := t.TempDir()
	s := Server{cfg: config.Config{StorageDir: dir}}
	for _, tt := range []struct {
		name string
		body string
		want int
	}{
		{"text.txt", "text", http.StatusUnsupportedMediaType},
		{"../text.md", "text", http.StatusBadRequest},
		{"invalid.md", "\xff", http.StatusBadRequest},
		{"large.md", strings.Repeat("x", maxMarkdownBytes+1), http.StatusRequestEntityTooLarge},
		{"invalid.pdf", "<html>", http.StatusBadRequest},
		{"invalid.epub", "<html>", http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api/import?name="+tt.name, strings.NewReader(tt.body))
			r.Header.Set("Content-Type", "application/octet-stream")
			w := httptest.NewRecorder()
			s.handleImport(w, r, store.User{})
			if w.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", w.Code, tt.want, w.Body)
			}
			files, err := os.ReadDir(dir)
			if err != nil || len(files) != 0 {
				t.Fatalf("temporary files were not cleaned up: %v, %v", files, err)
			}
		})
	}
}

func TestValidEPUBRequiresContainerAndMimetype(t *testing.T) {
	for _, tt := range []struct {
		name      string
		mimetype  string
		container bool
		want      bool
	}{
		{"epub", epubMIME, true, true},
		{"other mimetype", "application/zip", true, false},
		{"missing container", epubMIME, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var data bytes.Buffer
			book := zip.NewWriter(&data)
			file, err := book.Create("mimetype")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := file.Write([]byte(tt.mimetype)); err != nil {
				t.Fatal(err)
			}
			if tt.container {
				if _, err := book.Create("META-INF/container.xml"); err != nil {
					t.Fatal(err)
				}
			}
			if err := book.Close(); err != nil {
				t.Fatal(err)
			}
			if got := validDocument(bytes.NewReader(data.Bytes()), int64(data.Len()), "epub"); got != tt.want {
				t.Fatalf("validDocument = %t, want %t", got, tt.want)
			}
		})
	}
}
