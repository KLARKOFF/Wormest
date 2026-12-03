-- +goose Up
ALTER TABLE notes ADD COLUMN embedding_version integer;
ALTER TABLE notes ADD COLUMN embedding_retry_at timestamptz NOT NULL DEFAULT '-infinity';
CREATE INDEX notes_embedding_pending_idx ON notes (embedding_retry_at, updated_at)
    WHERE embedding_version IS DISTINCT FROM version;

-- +goose Down
DROP INDEX notes_embedding_pending_idx;
ALTER TABLE notes DROP COLUMN embedding_retry_at, DROP COLUMN embedding_version;
