-- +goose Up
-- Смещения в нормализованном тексте (в символах), в порядке страниц PDF / spine EPUB.
-- NULL у старых книг до фонового извлечения границ. Существующие векторы остаются доступны.
ALTER TABLE documents ADD COLUMN section_starts integer[];

-- +goose Down
ALTER TABLE documents DROP COLUMN section_starts;
