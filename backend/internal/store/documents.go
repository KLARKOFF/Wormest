package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrDuplicateDocument = errors.New("файл уже загружен")

type Document struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Kind      string    `json:"kind"`
	FileSize  int64     `json:"fileSize"`
	CreatedAt time.Time `json:"createdAt"`
	Status    string    `json:"status"`
	Match     string    `json:"match,omitempty"`
	Snippet   string    `json:"snippet,omitempty"`
}

func (s *Store) CreateDocument(ctx context.Context, userID, title, kind, path string, size int64, hash []byte) (Document, error) {
	var d Document
	err := s.pool.QueryRow(ctx, `
		INSERT INTO documents (owner_id, title, kind, file_path, file_size, sha256)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (owner_id, sha256) DO NOTHING
		RETURNING id, title, kind, file_size, created_at, status`,
		userID, title, kind, path, size, hash,
	).Scan(&d.ID, &d.Title, &d.Kind, &d.FileSize, &d.CreatedAt, &d.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return Document{}, ErrDuplicateDocument
	}
	return d, err
}

func (s *Store) ListDocuments(ctx context.Context, userID string) ([]Document, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, title, kind, file_size, created_at, status
		FROM documents WHERE owner_id = $1 AND kind IN ('pdf', 'epub')
		ORDER BY created_at DESC, id`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]Document{}, rows, func(row pgx.CollectableRow) (Document, error) {
		var d Document
		err := row.Scan(&d.ID, &d.Title, &d.Kind, &d.FileSize, &d.CreatedAt, &d.Status)
		return d, err
	})
}

func (s *Store) GetDocumentFile(ctx context.Context, userID, id string) (Document, string, error) {
	var d Document
	var path string
	err := s.pool.QueryRow(ctx, `
		SELECT id, title, kind, file_size, created_at, status, file_path
		FROM documents WHERE owner_id = $1 AND id = $2 AND kind IN ('pdf', 'epub')`,
		userID, id,
	).Scan(&d.ID, &d.Title, &d.Kind, &d.FileSize, &d.CreatedAt, &d.Status, &path)
	if errors.Is(err, pgx.ErrNoRows) {
		return Document{}, "", ErrNotFound
	}
	return d, path, err
}
