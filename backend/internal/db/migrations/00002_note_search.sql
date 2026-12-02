-- +goose Up
ALTER TABLE notes ADD COLUMN search_vector tsvector GENERATED ALWAYS AS (
    setweight(to_tsvector('russian', title), 'A') ||
    setweight(to_tsvector('russian', body), 'B')
) STORED;
CREATE INDEX notes_search_vector_idx ON notes USING gin (search_vector);

-- +goose Down
DROP INDEX notes_search_vector_idx;
ALTER TABLE notes DROP COLUMN search_vector;
