package store

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *Store) SearchDocuments(ctx context.Context, userID, query string) ([]Document, error) {
	const limit = 500
	rows, err := s.pool.Query(ctx, `
		WITH search AS (
		    SELECT lower($2::text) AS literal, plainto_tsquery('russian', $2) AS terms
		)
		SELECT d.id, d.title, d.kind, d.file_size, d.created_at, d.status,
		       CASE WHEN title.literal OR hit.literal_pos > 0 THEN 'literal' ELSE 'fulltext' END,
		       CASE WHEN hit.literal_pos > 0
		            THEN substring(hit.content FROM greatest(1, hit.literal_pos - 60) FOR 360)
		            WHEN hit.content IS NOT NULL
		            THEN replace(replace(ts_headline('russian', hit.content, s.terms,
		                 'MaxFragments=1, MaxWords=24, MinWords=8'), '<b>', ''), '</b>', '')
		            ELSE ''
		       END
		FROM documents d CROSS JOIN search s
		CROSS JOIN LATERAL (
		    SELECT strpos(lower(d.title), s.literal) > 0 AS literal,
		           ts_rank(to_tsvector('russian', d.title), s.terms) AS rank
		) title
		LEFT JOIN LATERAL (
		    SELECT c.content, strpos(lower(c.content), s.literal) AS literal_pos,
		           ts_rank(c.tsv, s.terms) AS rank
		    FROM chunks c WHERE c.document_id = d.id
		      AND (c.tsv @@ s.terms OR strpos(lower(c.content), s.literal) > 0)
		    ORDER BY (strpos(lower(c.content), s.literal) > 0) DESC, rank DESC, c.position, c.id
		    LIMIT 1
		) hit ON true
		WHERE d.owner_id = $1 AND d.kind IN ('pdf', 'epub')
		  AND (title.literal OR title.rank > 0 OR hit.content IS NOT NULL)
		ORDER BY (title.literal OR coalesce(hit.literal_pos > 0, false)) DESC,
		         title.literal DESC, (title.rank + coalesce(hit.rank, 0)) DESC, d.created_at DESC, d.id
		LIMIT $3`, userID, query, limit)
	if err != nil {
		return nil, err
	}
	documents, err := collectDocumentMatches(rows)
	if err != nil || len(documents) == limit || s.embed == nil {
		return documents, err
	}
	exclude := make([]string, len(documents))
	for i, doc := range documents {
		exclude[i] = doc.ID
	}
	semantic, err := s.semanticDocuments(ctx, userID, query, exclude, min(50, limit-len(documents)))
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("семантический поиск документов недоступен", "err", err)
		}
		return documents, nil
	}
	return append(documents, semantic...), nil
}

func (s *Store) semanticDocuments(ctx context.Context, userID, query string, exclude []string, limit int) ([]Document, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	vectors, err := s.embed.Embed(ctx, []string{query})
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT d.id, d.title, d.kind, d.file_size, d.created_at, d.status, 'semantic', left(best.content, 300)
		FROM documents d CROSS JOIN LATERAL (
		    SELECT c.content, c.embedding <=> $2::text::vector AS distance
		    FROM chunks c WHERE c.document_id = d.id AND c.embedding IS NOT NULL
		    ORDER BY distance, c.position, c.id LIMIT 1
		) best
		WHERE d.owner_id = $1 AND d.kind IN ('pdf', 'epub') AND d.status = 'ready'
		  AND d.id::text <> ALL($3::text[]) AND best.distance <= 0.45
		ORDER BY best.distance, d.created_at DESC, d.id
		LIMIT $4`, userID, vectors[0], exclude, limit)
	if err != nil {
		return nil, err
	}
	return collectDocumentMatches(rows)
}

func collectDocumentMatches(rows pgx.Rows) ([]Document, error) {
	return pgx.AppendRows([]Document{}, rows, func(row pgx.CollectableRow) (Document, error) {
		var d Document
		err := row.Scan(&d.ID, &d.Title, &d.Kind, &d.FileSize, &d.CreatedAt, &d.Status, &d.Match, &d.Snippet)
		return d, err
	})
}
