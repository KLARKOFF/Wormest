package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"time"

	"github.com/jackc/pgx/v5"

	"wormest/internal/documenttext"
	"wormest/internal/embedding"
)

func (s *Store) RunDocumentTextIndexer(ctx context.Context, log *slog.Logger, storageDir string) {
	runIndexLoop(ctx, log, "извлечение текста документа", func(ctx context.Context) (bool, error) {
		return s.indexNextDocumentText(ctx, storageDir)
	})
}

func (s *Store) indexNextDocumentText(ctx context.Context, storageDir string) (bool, error) {
	var id, file, kind string
	var backfill bool
	err := s.pool.QueryRow(ctx, `
		SELECT id, file_path, kind, status = 'ready' FROM documents
		WHERE kind IN ('pdf', 'epub') AND search_retry_at <= now()
		  AND (status = 'uploaded' OR (status = 'ready' AND section_starts IS NULL))
		ORDER BY status = 'ready', search_retry_at, created_at, id LIMIT 1`).Scan(&id, &file, &kind, &backfill)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	extractCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	doc, extractErr := documenttext.Extract(extractCtx, storageDir, file, kind)
	cancel()
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if errors.Is(extractErr, exec.ErrNotFound) {
		_, retryErr := s.pool.Exec(ctx, `
			UPDATE documents SET search_retry_at = now() + interval '5 minutes'
			WHERE id = $1 AND section_starts IS NULL`, id)
		return true, errors.Join(extractErr, retryErr)
	}

	if backfill {
		// Даже при ошибке не удаляем старый текст и не блокируем поиск.
		if extractErr != nil {
			doc.Starts = []int32{}
		}
		_, err := s.pool.Exec(ctx, `UPDATE documents SET section_starts = $2
			WHERE id = $1 AND section_starts IS NULL`, id, doc.Starts)
		return true, errors.Join(extractErr, err)
	}
	status, message := "ready", ""
	if extractErr != nil {
		status, message = "failed", "Не удалось извлечь текст"
	} else if doc.Text == "" {
		status, message = "failed", "В документе нет текстового слоя"
	}
	saveErr := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		updated, err := tx.Exec(ctx, `
			UPDATE documents SET status = $2, error = nullif($3, ''), search_retry_at = '-infinity', section_starts = $4
			WHERE id = $1 AND status = 'uploaded'`, id, status, message, doc.Starts)
		if err != nil || updated.RowsAffected() == 0 {
			return err
		}
		batch := &pgx.Batch{}
		for i, part := range embedding.Split("", doc.Text) {
			batch.Queue(`INSERT INTO chunks (document_id, position, content) VALUES ($1, $2, $3)`, id, i, part)
		}
		if batch.Len() == 0 {
			return nil
		}
		return tx.SendBatch(ctx, batch).Close()
	})
	if extractErr != nil {
		extractErr = fmt.Errorf("документ %s: %w", id, extractErr)
	}
	return true, errors.Join(extractErr, saveErr)
}

func (s *Store) RunDocumentEmbeddingIndexer(ctx context.Context, log *slog.Logger) {
	if s.embed != nil {
		runIndexLoop(ctx, log, "семантическая индексация документов", s.indexNextDocumentEmbeddings)
	}
}

func (s *Store) indexNextDocumentEmbeddings(ctx context.Context) (bool, error) {
	rows, err := s.pool.Query(ctx, `
		WITH pending AS (
		    SELECT d.id, d.title FROM documents d
		    WHERE d.kind IN ('pdf', 'epub') AND d.status = 'ready' AND d.search_retry_at <= now()
		      AND EXISTS (SELECT 1 FROM chunks c WHERE c.document_id = d.id AND c.embedding IS NULL)
		    ORDER BY d.search_retry_at, d.created_at, d.id LIMIT 1
		)
		SELECT p.id, c.id, p.title || E'\n' || c.content
		FROM pending p JOIN chunks c ON c.document_id = p.id AND c.embedding IS NULL
		ORDER BY c.position LIMIT 8`)
	if err != nil {
		return false, err
	}
	type pendingChunk struct {
		documentID string
		id         int64
		text       string
	}
	chunks, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (pendingChunk, error) {
		var c pendingChunk
		err := row.Scan(&c.documentID, &c.id, &c.text)
		return c, err
	})
	if err != nil || len(chunks) == 0 {
		return false, err
	}
	texts := make([]string, len(chunks))
	for i, chunk := range chunks {
		texts[i] = chunk.text
	}
	vectors, err := s.embed.Embed(ctx, texts)
	if err != nil {
		_, retryErr := s.pool.Exec(ctx, `
			UPDATE documents SET search_retry_at = now() + interval '30 seconds' WHERE id = $1`,
			chunks[0].documentID)
		return true, errors.Join(err, retryErr)
	}
	batch := &pgx.Batch{}
	for i, chunk := range chunks {
		batch.Queue(`UPDATE chunks SET embedding = $2::text::vector WHERE id = $1 AND embedding IS NULL`, chunk.id, vectors[i])
	}
	return true, s.pool.SendBatch(ctx, batch).Close()
}
