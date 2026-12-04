-- name: UpsertPerson :one
INSERT INTO people (id, server_id, account_id, name, created_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT (server_id, account_id) DO UPDATE SET name = excluded.name
RETURNING id;

-- name: UpsertPlayer :one
INSERT INTO players (id, server_id, device_id, name, platform, created_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (server_id, device_id) DO UPDATE SET name = excluded.name, platform = excluded.platform
RETURNING id;

-- name: GetTitleByRatingKey :one
SELECT * FROM titles WHERE server_id = ? AND rating_key = ?;

-- name: ShowTMDBID :one
SELECT show_tmdb_id FROM titles
WHERE server_id = ? AND show_rating_key = ? AND show_tmdb_id > 0
LIMIT 1;

-- name: CreateTitle :one
INSERT INTO titles (
    id, server_id, rating_key, kind, title, year,
    show_title, show_rating_key, season, episode,
    tmdb_id, show_tmdb_id, imdb_id, tvdb_id, duration_ms, matched, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: ListHistoryKeys :many
SELECT history_key FROM plays WHERE server_id = ?;

-- name: CreatePlay :exec
INSERT INTO plays (id, server_id, history_key, person_id, title_id, player_id, watched_at, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (server_id, history_key) DO NOTHING;

-- name: ListPlays :many
SELECT
    pl.id, pl.watched_at,
    pe.id AS person_id, pe.name AS person_name,
    t.id AS title_id, t.kind, t.title, t.year, t.show_title, t.season, t.episode,
    t.tmdb_id, t.show_tmdb_id, t.matched,
    COALESCE(py.name, '') AS player_name,
    COALESCE(py.platform, '') AS player_platform
FROM plays pl
JOIN people pe ON pe.id = pl.person_id
JOIN titles t  ON t.id = pl.title_id
LEFT JOIN players py ON py.id = pl.player_id
WHERE (sqlc.arg(person_id) = '' OR pl.person_id = sqlc.arg(person_id))
  AND (sqlc.arg(kind) = '' OR t.kind = sqlc.arg(kind))
  AND (sqlc.arg(search) = ''
       OR t.title LIKE '%' || sqlc.arg(search) || '%'
       OR t.show_title LIKE '%' || sqlc.arg(search) || '%')
ORDER BY pl.watched_at DESC, pl.id
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: CountPlays :one
SELECT COUNT(*)
FROM plays pl
JOIN titles t ON t.id = pl.title_id
WHERE (sqlc.arg(person_id) = '' OR pl.person_id = sqlc.arg(person_id))
  AND (sqlc.arg(kind) = '' OR t.kind = sqlc.arg(kind))
  AND (sqlc.arg(search) = ''
       OR t.title LIKE '%' || sqlc.arg(search) || '%'
       OR t.show_title LIKE '%' || sqlc.arg(search) || '%');

-- name: ListPeople :many
SELECT pe.id, pe.name,
       COUNT(pl.id) AS plays,
       COALESCE(MAX(pl.watched_at), '') AS last_watched_at
FROM people pe
LEFT JOIN plays pl ON pl.person_id = pe.id
GROUP BY pe.id
ORDER BY pe.name;

-- name: PlayTotals :one
SELECT COUNT(*) AS plays, COALESCE(MIN(watched_at), '') AS first_watched_at
FROM plays;
