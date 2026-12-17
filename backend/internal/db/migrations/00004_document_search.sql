-- +goose Up
ALTER TABLE documents ADD COLUMN search_retry_at timestamptz NOT NULL DEFAULT '-infinity';

CREATE INDEX documents_text_pending_idx ON documents (search_retry_at, created_at, id)
    WHERE kind IN ('pdf', 'epub') AND status = 'uploaded';

CREATE INDEX chunks_document_embedding_pending_idx ON chunks (document_id, position)
    WHERE document_id IS NOT NULL AND embedding IS NULL;

-- +goose Down
DROP INDEX chunks_document_embedding_pending_idx;
DROP INDEX documents_text_pending_idx;
ALTER TABLE documents DROP COLUMN search_retry_at;
