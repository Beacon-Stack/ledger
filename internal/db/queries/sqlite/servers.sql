-- name: GetServer :one
SELECT * FROM servers ORDER BY created_at ASC LIMIT 1;

-- name: CreateServer :one
INSERT INTO servers (id, kind, name, url, token, created_at, updated_at)
VALUES (?, 'plex', ?, ?, ?, ?, ?)
RETURNING *;

-- name: UpdateServerConnection :one
UPDATE servers SET name = ?, url = ?, token = ?, updated_at = ?
WHERE id = ?
RETURNING *;

-- name: RecordServerRead :exec
UPDATE servers SET last_read_at = ?, last_read_ok = ?, last_error = ?
WHERE id = ?;

-- name: RecordServerFullRead :exec
UPDATE servers SET last_full_read_at = ? WHERE id = ?;
