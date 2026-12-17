package store

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"wormest/internal/embedding"

	"github.com/jackc/pgx/v5"
)

func (s *Store) RunIndexer(ctx context.Context, log *slog.Logger) {
	if s.embed == nil {
		return
	}
	runIndexLoop(ctx, log, "индексация заметок", s.indexNext)
}

func runIndexLoop(ctx context.Context, log *slog.Logger, action string, next func(context.Context) (bool, error)) {
	for ctx.Err() == nil {
		worked, err := next(ctx)
		if err != nil && ctx.Err() == nil {
			log.Warn(action, "err", err)
		}
		if worked && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func (s *Store) indexNext(ctx context.Context) (bool, error) {
	var id, title, body string
	var version int
	err := s.pool.QueryRow(ctx, `SELECT id,title,body,version FROM notes
 WHERE embedding_version IS DISTINCT FROM version AND embedding_retry_at <= now()
 ORDER BY embedding_retry_at,updated_at,id LIMIT 1`).Scan(&id, &title, &body, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	parts := embedding.Split(title, body)
	vectors := make([]string, 0, len(parts))
	for i := 0; i < len(parts); i += 8 {
		v, e := s.embed.Embed(ctx, parts[i:min(i+8, len(parts))])
		if e != nil {
			_, retryErr := s.pool.Exec(ctx, `UPDATE notes SET embedding_retry_at=now()+interval '30 seconds' WHERE id=$1 AND version=$2`, id, version)
			return true, errors.Join(e, retryErr)
		}
		vectors = append(vectors, v...)
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var current int
		err := tx.QueryRow(ctx, `SELECT version FROM notes WHERE id=$1 FOR UPDATE`, id).Scan(&current)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if current != version {
			return nil
		}
		if _, err = tx.Exec(ctx, `DELETE FROM chunks WHERE note_id=$1`, id); err != nil {
			return err
		}
		for i, part := range parts {
			if _, err = tx.Exec(ctx, `INSERT INTO chunks(note_id,position,content,embedding) VALUES($1,$2,$3,$4::text::vector)`, id, i, part, vectors[i]); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE notes SET embedding_version=$2, embedding_retry_at='-infinity' WHERE id=$1`, id, version)
		return err
	})
	return true, err
}

func (s *Store) semanticNotes(ctx context.Context, userID, tag, query string) ([]NoteSummary, error) {
	vectors, err := s.embed.Embed(ctx, []string{query})
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT n.id,n.title,left(best.content,300),`+noteTagsAgg+`,n.updated_at
 FROM notes n CROSS JOIN LATERAL (
 SELECT c.content,c.embedding <=> $3::text::vector AS distance FROM chunks c
 WHERE c.note_id=n.id AND c.embedding IS NOT NULL
 ORDER BY c.embedding <=> $3::text::vector LIMIT 1
 ) best WHERE `+noteCanRead+` AND n.embedding_version=n.version
 AND ($2::text='' OR EXISTS (SELECT 1 FROM note_tags nt JOIN tags t ON t.id=nt.tag_id WHERE nt.note_id=n.id AND t.name=$2))
 AND best.distance <= 0.45 ORDER BY best.distance,n.updated_at DESC,n.id LIMIT 50`, userID, tag, vectors[0])
	if err != nil {
		return nil, err
	}
	return collectNotes(rows)
}
