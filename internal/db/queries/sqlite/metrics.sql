-- name: CountPlaysByKind :many
-- How many plays there are of movies and of episodes, and the running
-- time of what was played.
SELECT t.kind, COUNT(*) AS plays, CAST(SUM(t.duration_ms) AS INTEGER) AS duration_ms
FROM plays pl
JOIN titles t ON t.id = pl.title_id
GROUP BY t.kind;

-- name: CountTitlesByKind :many
-- artwork_wanted counts the titles ListTitlesWithoutArtwork returns.
SELECT kind, matched, COUNT(*) AS titles,
       CAST(SUM(tmdb_id = 0) AS INTEGER) AS without_tmdb_id,
       CAST(SUM(matched = TRUE AND artwork_at = '') AS INTEGER) AS artwork_wanted
FROM titles
GROUP BY kind, matched;

-- name: RecordSummary :one
SELECT
    (SELECT COUNT(*) FROM people) AS people,
    (SELECT COUNT(*) FROM players) AS players,
    (SELECT COUNT(DISTINCT show_rating_key) FROM titles WHERE show_rating_key <> '') AS shows,
    CAST(COALESCE((SELECT MIN(watched_at) FROM plays), '') AS TEXT) AS first_watched_at,
    CAST(COALESCE((SELECT MAX(watched_at) FROM plays), '') AS TEXT) AS last_watched_at;
