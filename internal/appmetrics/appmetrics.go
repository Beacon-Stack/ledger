// Package appmetrics adds Ledger's own figures to what /metrics serves:
// how large the play record is, whether it can be relied on, and how the
// last read of the media server's history went. The reads and the
// requests to Plex are counted as they happen in internal/core/plays
// (metrics.go); the figures every Beacon app has in common (requests, log
// lines, memory) come from pulse/pkg/metrics.
package appmetrics

import (
	"context"
	"database/sql"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/beacon-stack/pulse/pkg/metrics"

	"github.com/beacon-stack/ledger/internal/core/plays"
	dbgen "github.com/beacon-stack/ledger/internal/db/generated"
	"github.com/beacon-stack/ledger/internal/pulse"
)

// Deps is where the figures are read from. Anything nil is left out.
type Deps struct {
	DB    *sql.DB
	Plays *plays.Service
	// ReadQueued reports whether a read of the history someone asked for
	// is still waiting to start.
	ReadQueued func() bool
	// WSClients is how many browsers hold a live-update connection, and
	// WSDropped how many events they were too slow to take.
	WSClients func() int
	WSDropped func() int64
	// PulseState is the state of the registration with Pulse, one of
	// pulse.States.
	PulseState func() string
}

// Register adds Ledger's figures to m.
func Register(m *metrics.Registry, d Deps) {
	if d.DB != nil {
		m.Snapshot("record", func(ctx context.Context, s *metrics.Set) error { return record(ctx, d.DB, s) })
		m.Snapshot("database", func(ctx context.Context, s *metrics.Set) error { return database(ctx, d.DB, s) })
	}
	if d.Plays != nil {
		m.Snapshot("history", func(ctx context.Context, s *metrics.Set) error { return history(ctx, d.Plays, s) })
	}
	if d.ReadQueued != nil {
		m.Gauge("ledger_history_read_queued", "1 while a read of the history someone asked for waits to start.", func() float64 { return flag(d.ReadQueued()) })
	}
	if d.WSClients != nil {
		m.Gauge("ledger_websocket_clients", "Browsers holding a live-update connection.", func() float64 { return float64(d.WSClients()) })
	}
	if d.WSDropped != nil {
		m.Registerer().MustRegister(prometheus.NewCounterFunc(prometheus.CounterOpts{
			Name: "ledger_websocket_events_dropped_total",
			Help: "Live updates not delivered because a browser was too slow to take them, counted once per browser.",
		}, func() float64 { return float64(d.WSDropped()) }))
	}
	if d.PulseState != nil {
		m.Snapshot("pulse", func(_ context.Context, s *metrics.Set) error {
			now := d.PulseState()
			for _, state := range pulse.States {
				s.Gauge("ledger_pulse_state", "The registration with Pulse: 1 for the state it is in, 0 for the others. failed means Ledger gave up and runs on its own until it restarts. beacon_pulse_connected follows the heartbeats after that.", flag(state == now), "state", state)
			}
			return nil
		})
	}
}

func flag(on bool) float64 {
	if on {
		return 1
	}
	return 0
}

func yesNo(on bool) string {
	if on {
		return "true"
	}
	return "false"
}

// timestamp adds a point in time in Unix seconds, and nothing when there
// is none: 0 would read as 1970.
func timestamp(s *metrics.Set, name, help string, t time.Time) {
	if !t.IsZero() {
		s.Gauge(name, help, float64(t.Unix()))
	}
}

// record counts what the play record holds.
func record(ctx context.Context, db *sql.DB, s *metrics.Set) error {
	q := dbgen.New(db)

	played, err := q.CountPlaysByKind(ctx)
	if err != nil {
		return err
	}
	// Both kinds are always sent, so "none yet" reads as 0.
	plays := map[string]dbgen.CountPlaysByKindRow{"movie": {}, "episode": {}}
	for _, row := range played {
		plays[row.Kind] = row
	}
	for kind, row := range plays {
		s.Gauge("ledger_plays", "Completed plays on record, by kind.", float64(row.Plays), "kind", kind)
		s.Gauge("ledger_plays_running_time_seconds", "Running time of every play on record added up, by kind. It is the titles' length, not measured viewing time.", float64(row.DurationMs)/1000, "kind", kind)
	}

	rows, err := q.CountTitlesByKind(ctx)
	if err != nil {
		return err
	}
	type key struct {
		kind    string
		matched bool
	}
	titles := map[key]int64{{"movie", true}: 0, {"movie", false}: 0, {"episode", true}: 0, {"episode", false}: 0}
	noID := map[string]int64{"movie": 0, "episode": 0}
	var artworkWanted int64
	for _, row := range rows {
		titles[key{row.Kind, row.Matched}] = row.Titles
		noID[row.Kind] += row.WithoutTmdbID
		artworkWanted += row.ArtworkWanted
	}
	for k, n := range titles {
		s.Gauge("ledger_titles", "Different movies and episodes on record, by kind and whether their details were found on the media server (false: already deleted when the play was first seen).", float64(n), "kind", k.kind, "matched", yesNo(k.matched))
	}
	for kind, n := range noID {
		s.Gauge("ledger_titles_without_tmdb_id", "Titles on record with no TMDB id, which other apps cannot match to their own.", float64(n), "kind", kind)
	}
	s.Gauge("ledger_titles_awaiting_artwork", "Titles whose pictures are still to be looked up, at the next full read.", float64(artworkWanted))

	sum, err := q.RecordSummary(ctx)
	if err != nil {
		return err
	}
	s.Gauge("ledger_shows", "Different shows on record.", float64(sum.Shows))
	s.Gauge("ledger_people", "People seen in the history.", float64(sum.People))
	s.Gauge("ledger_players", "Devices seen in the history.", float64(sum.Players))
	for _, at := range []struct{ name, help, value string }{
		{"ledger_oldest_play_timestamp_seconds", "When the oldest play on record was watched, in Unix time.", sum.FirstWatchedAt},
		{"ledger_newest_play_timestamp_seconds", "When the newest play on record was watched, in Unix time.", sum.LastWatchedAt},
	} {
		if t, err := time.Parse(time.RFC3339, at.value); err == nil {
			timestamp(s, at.name, at.help, t)
		}
	}
	return nil
}

// database reads how large the database is. sqlc does not take pragmas,
// so this query is here.
func database(ctx context.Context, db *sql.DB, s *metrics.Set) error {
	var size int64
	if err := db.QueryRowContext(ctx, `SELECT page_count * page_size FROM pragma_page_count(), pragma_page_size()`).Scan(&size); err != nil {
		return err
	}
	s.Gauge("ledger_database_size_bytes", "Size of the database, without its write-ahead log.", float64(size))
	return nil
}

// history says whether the record is kept up to date. What is stored on
// the server row outlives a restart, so these hold from the first scrape.
func history(ctx context.Context, svc *plays.Service, s *metrics.Set) error {
	srv, err := svc.GetServer(ctx)
	if err != nil {
		return err
	}
	cov, err := svc.Coverage(ctx)
	if err != nil {
		return err
	}
	s.Gauge("ledger_media_server_configured", "1 when a media server has been set up.", flag(srv.Configured))
	s.Gauge("ledger_record_trusted", "1 when the record can be relied on: a media server is set up and its last read worked and is recent. The same answer as GET /api/v1/coverage.", flag(cov.Trusted))
	if !srv.LastReadAt.IsZero() {
		timestamp(s, "ledger_history_last_read_timestamp_seconds", "When the last read of the history started, whether or not it worked, in Unix time.", srv.LastReadAt)
		s.Gauge("ledger_history_last_read_success", "1 when the last read of the history worked.", flag(srv.LastReadOK))
	}
	timestamp(s, "ledger_history_last_full_read_timestamp_seconds", "When all of the history was last read with success, in Unix time.", srv.LastFullReadAt)
	return nil
}
