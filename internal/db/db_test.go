package db

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/pressly/goose/v3"

	"github.com/beacon-stack/tracker/internal/config"
)

func openTestDB(t *testing.T) *DB {
	t.Helper()
	d, err := Open(config.DatabaseConfig{Path: filepath.Join(t.TempDir(), "tracker.db")})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func TestOpen_RequiresPath(t *testing.T) {
	if _, err := Open(config.DatabaseConfig{}); err == nil {
		t.Fatal("expected an error for an empty database path")
	}
}

func TestMigrate_CreatesSchema(t *testing.T) {
	d := openTestDB(t)
	if err := Migrate(d.SQL); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	// Running again must be a no-op, as it is on every restart.
	if err := Migrate(d.SQL); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}

	rows, err := d.SQL.Query(`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name != 'goose_db_version'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		got = append(got, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	sort.Strings(got)
	want := []string{"people", "players", "plays", "servers", "titles"}
	if len(got) != len(want) {
		t.Fatalf("tables = %v; want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tables = %v; want %v", got, want)
		}
	}
}

// The schema relies on these pragmas: foreign keys for the ON DELETE
// rules, WAL so the UI can read while the history is being stored.
func TestOpen_Pragmas(t *testing.T) {
	d := openTestDB(t)
	var fk int
	if err := d.SQL.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys = %d, %v; want 1", fk, err)
	}
	var mode string
	if err := d.SQL.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal_mode = %q, %v; want wal", mode, err)
	}
}

func TestSchema_Constraints(t *testing.T) {
	d := openTestDB(t)
	if err := Migrate(d.SQL); err != nil {
		t.Fatal(err)
	}
	const now = "2026-01-01T00:00:00Z"
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := d.SQL.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	mustFail := func(why, q string, args ...any) {
		t.Helper()
		if _, err := d.SQL.Exec(q, args...); err == nil {
			t.Fatalf("%s: expected the insert to be rejected", why)
		}
	}

	mustExec(`INSERT INTO servers (id, url, token, created_at, updated_at) VALUES ('s1', 'http://plex', 't', ?, ?)`, now, now)
	mustFail("unknown server kind",
		`INSERT INTO servers (id, kind, url, token, created_at, updated_at) VALUES ('s2', 'vhs', 'http://x', 't', ?, ?)`, now, now)

	mustExec(`INSERT INTO people (id, server_id, account_id, name, created_at) VALUES ('p1', 's1', 1, 'Sam', ?)`, now)
	mustFail("same account twice",
		`INSERT INTO people (id, server_id, account_id, name, created_at) VALUES ('p2', 's1', 1, 'Sam again', ?)`, now)

	mustExec(`INSERT INTO players (id, server_id, device_id, name, created_at) VALUES ('d1', 's1', 4, 'TV', ?)`, now)

	mustExec(`INSERT INTO titles (id, server_id, rating_key, kind, title, created_at) VALUES ('t1', 's1', '100', 'movie', 'Heat', ?)`, now)
	mustFail("same item twice",
		`INSERT INTO titles (id, server_id, rating_key, kind, title, created_at) VALUES ('t2', 's1', '100', 'movie', 'Heat', ?)`, now)
	mustFail("unknown kind",
		`INSERT INTO titles (id, server_id, rating_key, kind, title, created_at) VALUES ('t3', 's1', '101', 'song', 'x', ?)`, now)

	mustExec(`INSERT INTO plays (id, server_id, history_key, person_id, title_id, player_id, watched_at, created_at) VALUES ('y1', 's1', '/h/1', 'p1', 't1', 'd1', ?, ?)`, now, now)
	mustFail("same history entry twice",
		`INSERT INTO plays (id, server_id, history_key, person_id, title_id, watched_at, created_at) VALUES ('y2', 's1', '/h/1', 'p1', 't1', ?, ?)`, now, now)

	// A play outlives its player; nothing outlives its server.
	mustExec(`DELETE FROM players WHERE id = 'd1'`)
	var n int
	if err := d.SQL.QueryRow(`SELECT COUNT(*) FROM plays WHERE player_id IS NULL`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("plays without a player after deleting it = %d, %v; want 1", n, err)
	}
	mustExec(`DELETE FROM servers WHERE id = 's1'`)
	for _, table := range []string{"people", "titles", "plays"} {
		if err := d.SQL.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("%s rows after deleting the server = %d; want 0", table, n)
		}
	}
}

func TestMigrate_DownAndUp(t *testing.T) {
	d := openTestDB(t)
	if err := Migrate(d.SQL); err != nil {
		t.Fatal(err)
	}
	if err := goose.DownTo(d.SQL, "migrations", 0); err != nil {
		t.Fatalf("down: %v", err)
	}
	if err := Migrate(d.SQL); err != nil {
		t.Fatalf("up after down: %v", err)
	}
}

// The database holds provider passwords, so only its owner may read it,
// including a file left wide open by an earlier version.
func TestOpen_RestrictsFileMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracker.db")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := Open(config.DatabaseConfig{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := Migrate(d.SQL); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		info, err := os.Stat(p)
		if err != nil {
			continue // not every journal file exists at every moment
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Errorf("%s has mode %o, want 600", filepath.Base(p), mode)
		}
	}
}
