package store

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"wormest/internal/embedding"
)

type SearchResponse struct {
	Items               []*SearchResult `json:"items"`
	SemanticUnavailable bool            `json:"semanticUnavailable,omitempty"`
	Indexing            bool            `json:"indexing,omitempty"`
	Truncated           bool            `json:"truncated,omitempty"`
}

// Текст заметки актуален сразу после правки. Векторы используем только
// для той версии, на которой их рассчитали. Каждый режим может дать
// собственные фрагменты даже при совпадении в заголовке.
const searchSQL = `
WITH sources AS (
	SELECT n.id, 'note' AS kind, n.title, f.is_title, f.content, 0 AS position,
	       NULL::integer[] AS starts, true AS searchable, NULL::float8 AS distance
	FROM notes n CROSS JOIN LATERAL (VALUES (true,n.title),(false,n.body)) f(is_title,content)
	WHERE ` + noteCanRead + ` AND ($3 OR $4) AND $6 <> 'documents'
	  AND ($7 = '' OR EXISTS (SELECT 1 FROM note_tags nt JOIN tags t ON t.id=nt.tag_id
	                           WHERE nt.note_id=n.id AND t.name=$7))
	UNION ALL
	SELECT n.id, 'note', n.title, n.body = '', c.content, c.position, NULL, false,
	       c.embedding <=> $5::text::vector
	FROM notes n JOIN chunks c ON c.note_id=n.id
	WHERE ` + noteCanRead + ` AND $5 IS NOT NULL AND $6 <> 'documents'
	  AND n.embedding_version=n.version AND c.embedding IS NOT NULL
	  AND ($7 = '' OR EXISTS (SELECT 1 FROM note_tags nt JOIN tags t ON t.id=nt.tag_id
	                           WHERE nt.note_id=n.id AND t.name=$7))
	UNION ALL
	SELECT d.id, d.kind, d.title, true, d.title, 0, NULL, true, NULL
	FROM documents d WHERE d.owner_id=$1 AND d.kind IN ('pdf','epub')
	  AND ($3 OR $4) AND $6 <> 'notes' AND $7 = ''
	UNION ALL
	SELECT d.id, d.kind, d.title, false, c.content, c.position, d.section_starts, true,
	       CASE WHEN $5 IS NOT NULL THEN c.embedding <=> $5::text::vector END
	FROM documents d JOIN chunks c ON d.id=c.document_id
	WHERE d.owner_id=$1 AND d.kind IN ('pdf','epub') AND $6 <> 'notes' AND $7 = ''
	  AND (($3 AND strpos(lower(c.content),lower($2))>0)
	       OR ($4 AND c.tsv @@ plainto_tsquery('russian',$2))
	       OR ($5 IS NOT NULL AND c.embedding <=> $5::text::vector <= 0.45))
), matches AS (
	SELECT *, ($3 AND searchable AND strpos(lower(content),lower($2))>0) AS literal,
	       ($4 AND searchable AND to_tsvector('russian',content) @@ plainto_tsquery('russian',$2)) AS forms
	FROM sources
)
SELECT id, kind, title, is_title, content, position, starts, literal,
       CASE WHEN forms THEN ts_headline('russian',content,plainto_tsquery('russian',$2),
            'HighlightAll=true, StartSel=___WS___, StopSel=___WE___') ELSE '' END,
       coalesce(distance <= 0.45,false)
FROM matches WHERE literal OR forms OR distance <= 0.45
ORDER BY literal DESC, forms DESC, is_title DESC, distance, id, position`

func (s *Store) Search(ctx context.Context, userID, query, scope, tag string, modes SearchModes) (SearchResponse, error) {
	out := SearchResponse{Items: []*SearchResult{}}
	var vector *string
	if modes.Semantic {
		if s.embed != nil {
			embedCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			vectors, err := s.embed.Embed(embedCtx, []string{query})
			cancel()
			if err == nil {
				vector = &vectors[0]
			} else if ctx.Err() == nil {
				slog.Warn("семантический поиск недоступен", "err", err)
			}
		}
		out.SemanticUnavailable = vector == nil
	}
	if !modes.Literal && !modes.Fulltext && vector == nil {
		return out, nil
	}
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM documents d WHERE d.owner_id=$1 AND d.kind IN ('pdf','epub')
		  AND $2 <> 'notes' AND $3 = ''
		  AND (d.status IN ('uploaded','processing') OR ($4 AND d.status='ready' AND EXISTS (
		    SELECT 1 FROM chunks c WHERE c.document_id=d.id AND c.embedding IS NULL)))
	) OR EXISTS (
		SELECT 1 FROM notes n WHERE $4 AND $2 <> 'documents' AND `+noteCanRead+`
		  AND n.embedding_version IS DISTINCT FROM n.version
		  AND ($3 = '' OR EXISTS (SELECT 1 FROM note_tags nt JOIN tags t ON t.id=nt.tag_id
		                           WHERE nt.note_id=n.id AND t.name=$3))
	)`, userID, scope, tag, vector != nil).Scan(&out.Indexing)
	if err != nil {
		return out, err
	}
	rows, err := s.pool.Query(ctx, searchSQL, userID, query, modes.Literal, modes.Fulltext, vector, scope, tag)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	byID := map[string]*SearchResult{}
	for rows.Next() {
		var id, kind, title, content, marked string
		var position int
		var literal, semantic bool
		var p passage
		if err := rows.Scan(&id, &kind, &title, &p.title, &content, &position, &p.sections, &literal, &marked, &semantic); err != nil {
			return out, err
		}
		key := kind + ":" + id
		r := byID[key]
		if r == nil {
			if len(out.Items) >= 500 {
				out.Truncated = true
				continue
			}
			r = &SearchResult{ID: id, Kind: kind, Title: title, counts: map[string]int{}}
			byID[key] = r
		}
		if semantic && kind == "note" && !p.title {
			content = strings.TrimPrefix(content, strings.TrimSpace(title)+"\n")
		}
		p.text = []rune(content)
		p.start = position * embedding.ChunkStep
		empty := len(r.Hits) == 0
		if literal {
			r.literal(p, query)
		}
		if marked != "" {
			r.forms(p, marked)
		}
		if semantic {
			r.add(p, "semantic", 0, len(p.text))
		}
		if empty && len(r.Hits) > 0 {
			out.Items = append(out.Items, r)
		}
	}
	return out, rows.Err()
}
