-- +goose Up

-- The media server plays are read from. One row today; the table allows
-- more later.
CREATE TABLE servers (
    id                TEXT PRIMARY KEY,
    kind              TEXT NOT NULL DEFAULT 'plex' CHECK (kind IN ('plex')),
    name              TEXT NOT NULL DEFAULT '',
    url               TEXT NOT NULL,
    token             TEXT NOT NULL,
    -- When the history was last read, whether that read worked, and what
    -- went wrong if it did not. Empty until the first read.
    last_read_at      TEXT NOT NULL DEFAULT '',
    last_read_ok      BOOLEAN NOT NULL DEFAULT FALSE,
    last_error        TEXT NOT NULL DEFAULT '',
    -- When the whole history (not only what was new) was last read.
    last_full_read_at TEXT NOT NULL DEFAULT '',
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL
);

-- A person on the media server (a Plex account).
CREATE TABLE people (
    id         TEXT PRIMARY KEY,
    server_id  TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    account_id INTEGER NOT NULL,
    name       TEXT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (server_id, account_id)
);

-- A device something was played on.
CREATE TABLE players (
    id         TEXT PRIMARY KEY,
    server_id  TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    device_id  INTEGER NOT NULL,
    name       TEXT NOT NULL DEFAULT '',
    platform   TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    UNIQUE (server_id, device_id)
);

-- A movie or episode that was played. Its details are copied here when
-- the play is first seen, so the play keeps them after the item is
-- deleted from the media server.
CREATE TABLE titles (
    id              TEXT PRIMARY KEY,
    server_id       TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    -- The media server's own id for the item.
    rating_key      TEXT NOT NULL,
    kind            TEXT NOT NULL CHECK (kind IN ('movie', 'episode')),
    title           TEXT NOT NULL,
    year            INTEGER NOT NULL DEFAULT 0,
    -- Episodes only: the show, and where the episode sits in it.
    show_title      TEXT NOT NULL DEFAULT '',
    show_rating_key TEXT NOT NULL DEFAULT '',
    season          INTEGER NOT NULL DEFAULT 0,
    episode         INTEGER NOT NULL DEFAULT 0,
    -- Ids, 0 or empty when unknown. tmdb_id is the movie's or the
    -- episode's own; show_tmdb_id is the show's.
    tmdb_id         INTEGER NOT NULL DEFAULT 0,
    show_tmdb_id    INTEGER NOT NULL DEFAULT 0,
    imdb_id         TEXT NOT NULL DEFAULT '',
    tvdb_id         INTEGER NOT NULL DEFAULT 0,
    duration_ms     INTEGER NOT NULL DEFAULT 0,
    -- False when the item was already gone from the media server when
    -- its play was first seen: only what the history says is known.
    matched         BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TEXT NOT NULL,
    UNIQUE (server_id, rating_key)
);

CREATE INDEX idx_titles_tmdb      ON titles(kind, tmdb_id);
CREATE INDEX idx_titles_show_tmdb ON titles(show_tmdb_id);

-- One completed play.
CREATE TABLE plays (
    id          TEXT PRIMARY KEY,
    server_id   TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    -- The media server's id for this history entry; a play is stored once
    -- however often the history is read.
    history_key TEXT NOT NULL,
    person_id   TEXT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    title_id    TEXT NOT NULL REFERENCES titles(id) ON DELETE CASCADE,
    player_id   TEXT REFERENCES players(id) ON DELETE SET NULL,
    watched_at  TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    UNIQUE (server_id, history_key)
);

CREATE INDEX idx_plays_watched ON plays(watched_at DESC);
CREATE INDEX idx_plays_person  ON plays(person_id, watched_at DESC);
CREATE INDEX idx_plays_title   ON plays(title_id);

-- +goose Down

DROP TABLE IF EXISTS plays;
DROP TABLE IF EXISTS titles;
DROP TABLE IF EXISTS players;
DROP TABLE IF EXISTS people;
DROP TABLE IF EXISTS servers;
