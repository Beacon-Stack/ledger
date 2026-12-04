-- +goose Up

-- Where the media server keeps a title's pictures, as paths on that
-- server. thumb is the item's own picture (a movie's poster, an episode's
-- still); show_thumb is the show's poster, for episodes; art is the wide
-- background. Empty when the item has none or was already gone.
ALTER TABLE titles ADD COLUMN thumb TEXT NOT NULL DEFAULT '';
ALTER TABLE titles ADD COLUMN show_thumb TEXT NOT NULL DEFAULT '';
ALTER TABLE titles ADD COLUMN art TEXT NOT NULL DEFAULT '';
-- When the pictures were last looked up; empty for titles stored before
-- pictures were recorded, which are looked up on the next full read.
ALTER TABLE titles ADD COLUMN artwork_at TEXT NOT NULL DEFAULT '';

-- +goose Down

ALTER TABLE titles DROP COLUMN artwork_at;
ALTER TABLE titles DROP COLUMN art;
ALTER TABLE titles DROP COLUMN show_thumb;
ALTER TABLE titles DROP COLUMN thumb;
