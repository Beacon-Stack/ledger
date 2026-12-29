package appmetrics_test

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/beacon-stack/pulse/pkg/metrics"

	"github.com/beacon-stack/ledger/internal/api"
	"github.com/beacon-stack/ledger/internal/api/middleware"
	v1 "github.com/beacon-stack/ledger/internal/api/v1"
	"github.com/beacon-stack/ledger/internal/api/ws"
	"github.com/beacon-stack/ledger/internal/appmetrics"
	"github.com/beacon-stack/ledger/internal/config"
	"github.com/beacon-stack/ledger/internal/core/plays"
	"github.com/beacon-stack/ledger/internal/core/plextest"
	"github.com/beacon-stack/ledger/internal/pulse"
	"github.com/beacon-stack/ledger/internal/testutil"
)

const apiKey = "test-api-key-12345"

type env struct {
	url  string
	db   *sql.DB
	svc  *plays.Service
	plex *plextest.Server
}

// newEnv is Ledger with an empty record and a fake Plex server it is not
// connected to yet, served the way main wires it.
func newEnv(t *testing.T, settings middleware.AuthSettings) *env {
	t.Helper()
	m := metrics.New(metrics.Options{App: "ledger", Version: "test", BuildTime: "now"})
	logger := m.WrapLogger(slog.New(slog.NewTextHandler(io.Discard, nil)))
	e := &env{db: testutil.DB(t), plex: plextest.New(t)}
	e.svc = plays.New(e.db, nil, logger)
	e.svc.SetHTTPClient(e.plex.Client())
	e.svc.Instrument(m.Registerer())
	collector := plays.NewCollector(e.svc)
	// Asked for and, with no collector running, never started.
	collector.ReadNow()
	hub := ws.NewHub(logger)
	m.DB(e.db, "main")
	appmetrics.Register(m, appmetrics.Deps{
		DB:         e.db,
		Plays:      e.svc,
		ReadQueued: collector.Queued,
		WSClients:  hub.Clients,
		WSDropped:  hub.Dropped,
		PulseState: func() string { return pulse.StateFailed },
	})
	ts := httptest.NewServer(api.NewRouter(api.RouterConfig{
		Auth:         config.Secret(apiKey),
		AuthSettings: settings,
		Logger:       logger,
		StartTime:    time.Now(),
		WSHub:        hub,
		Plays:        &v1.PlayDeps{Plays: e.svc, Collector: collector},
		Metrics:      m,
	}))
	t.Cleanup(ts.Close)
	e.url = ts.URL
	return e
}

func (e *env) connect(t *testing.T) {
	t.Helper()
	if _, err := e.svc.SetServer(context.Background(), e.plex.URL, plextest.Token); err != nil {
		t.Fatal(err)
	}
}

func send(t *testing.T, req *http.Request) (status int, cookies []*http.Cookie, answer string) {
	t.Helper()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Cookies(), string(body)
}

func get(t *testing.T, url string, hdr ...string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		if hdr[i] == "Host" {
			req.Host = hdr[i+1]
			continue
		}
		req.Header.Set(hdr[i], hdr[i+1])
	}
	code, _, body := send(t, req)
	return code, body
}

func (e *env) scrape(t *testing.T) string {
	t.Helper()
	code, body := get(t, e.url+"/metrics", "X-Api-Key", apiKey)
	if code != http.StatusOK {
		t.Fatalf("/metrics = %d %s", code, body)
	}
	return body
}

func has(t *testing.T, body string, lines ...string) {
	t.Helper()
	have := map[string]bool{}
	for _, line := range strings.Split(body, "\n") {
		have[line] = true
	}
	for _, want := range lines {
		if !have[want] {
			name, _, _ := strings.Cut(want, "{")
			var near []string
			for line := range have {
				if strings.HasPrefix(line, name) {
					near = append(near, "  "+line)
				}
			}
			t.Errorf("the scrape has no line\n  %s\nlines about it:\n%s", want, strings.Join(near, "\n"))
		}
	}
}

func lacks(t *testing.T, body string, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if strings.Contains(body, text) {
			t.Errorf("the scrape contains %q", text)
		}
	}
}

// value returns the figure of a series.
func value(t *testing.T, body, series string) float64 {
	t.Helper()
	for _, line := range strings.Split(body, "\n") {
		if rest, ok := strings.CutPrefix(line, series+" "); ok {
			v, err := strconv.ParseFloat(rest, 64)
			if err != nil {
				t.Fatal(err)
			}
			return v
		}
	}
	t.Fatalf("the scrape has no series %s", series)
	return 0
}

func TestMetrics_LedgerFigures(t *testing.T) {
	e := newEnv(t, middleware.AuthSettings{})
	ctx := context.Background()
	watched := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	e.plex.Items["100"] = plextest.MovieItem("100", "Heat", 1995, 949)
	e.plex.Items["101"] = plextest.MovieItem("101", "Home Video", 2020, 0)
	e.plex.Items["301"] = plextest.EpisodeItem("301", "300", "Slow Horses", "Work Drinks", 1, 2, 7002)
	e.plex.Items["300"] = plextest.ShowItem("300", "Slow Horses", 95480)
	e.plex.History = []plextest.Play{
		{HistoryKey: "/h/5", RatingKey: "999", Kind: "movie", Title: "Deleted", ViewedAt: watched.Unix(), AccountID: 1, DeviceID: 4},
		{HistoryKey: "/h/4", RatingKey: "301", Kind: "episode", Title: "Work Drinks", ShowTitle: "Slow Horses", Season: 1, Episode: 2, ViewedAt: watched.Add(-time.Hour).Unix(), AccountID: 2, DeviceID: 7},
		{HistoryKey: "/h/3", RatingKey: "101", Kind: "movie", Title: "Home Video", ViewedAt: watched.Add(-2 * time.Hour).Unix(), AccountID: 1, DeviceID: 4},
		{HistoryKey: "/h/2", RatingKey: "100", Kind: "movie", Title: "Heat", ViewedAt: watched.Add(-3 * time.Hour).Unix(), AccountID: 1, DeviceID: 4},
		{HistoryKey: "/h/1", RatingKey: "100", Kind: "movie", Title: "Heat", ViewedAt: watched.Add(-24 * time.Hour).Unix(), AccountID: 1, DeviceID: 4},
	}
	e.connect(t)
	started := time.Now().Unix()
	// The first read is a full one; the second finds nothing new.
	for range 2 {
		if _, err := e.svc.Read(ctx, false); err != nil {
			t.Fatal(err)
		}
	}
	// The same picture twice: one request to Plex, one answer from memory.
	for range 2 {
		if _, _, err := e.svc.Image(ctx, "/library/metadata/100/thumb/1700000001", plays.ImagePoster); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.svc.Now(ctx); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`UPDATE titles SET artwork_at = '' WHERE rating_key = '100'`,
		`UPDATE servers SET last_full_read_at = '2026-12-28T12:00:00Z'`,
	} {
		if _, err := e.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	// A request, so the shared HTTP figures have something to show.
	get(t, e.url+"/health")

	body := e.scrape(t)
	has(t, body,
		`ledger_plays{app="ledger",kind="movie"} 4`,
		`ledger_plays{app="ledger",kind="episode"} 1`,
		// Two hours each for three plays; the deleted movie has no length.
		`ledger_plays_running_time_seconds{app="ledger",kind="movie"} 21600`,
		`ledger_plays_running_time_seconds{app="ledger",kind="episode"} 2912.163`,
		`ledger_titles{app="ledger",kind="movie",matched="true"} 2`,
		`ledger_titles{app="ledger",kind="movie",matched="false"} 1`,
		`ledger_titles{app="ledger",kind="episode",matched="true"} 1`,
		`ledger_titles{app="ledger",kind="episode",matched="false"} 0`,
		`ledger_titles_without_tmdb_id{app="ledger",kind="movie"} 2`,
		`ledger_titles_without_tmdb_id{app="ledger",kind="episode"} 0`,
		`ledger_titles_awaiting_artwork{app="ledger"} 1`,
		`ledger_shows{app="ledger"} 1`,
		`ledger_people{app="ledger"} 2`,
		`ledger_players{app="ledger"} 2`,
		`ledger_newest_play_timestamp_seconds{app="ledger"} 1.7984592e+09`,
		`ledger_oldest_play_timestamp_seconds{app="ledger"} 1.7983728e+09`,
		`ledger_media_server_configured{app="ledger"} 1`,
		`ledger_record_trusted{app="ledger"} 1`,
		`ledger_history_last_read_success{app="ledger"} 1`,
		`ledger_history_last_full_read_timestamp_seconds{app="ledger"} 1.7984592e+09`,
		`ledger_history_reads_total{app="ledger",kind="full",outcome="ok"} 1`,
		`ledger_history_reads_total{app="ledger",kind="recent",outcome="ok"} 1`,
		`ledger_history_reads_total{app="ledger",kind="recent",outcome="failed"} 0`,
		`ledger_history_read_duration_seconds_count{app="ledger",kind="full"} 1`,
		`ledger_history_read_running{app="ledger"} 0`,
		`ledger_history_read_queued{app="ledger"} 1`,
		`ledger_plays_added_total{app="ledger"} 5`,
		`ledger_plex_requests_total{app="ledger",outcome="ok",request="identify"} 1`,
		`ledger_plex_requests_total{app="ledger",outcome="ok",request="history"} 2`,
		// Two movies, the episode and its show; the fifth is gone.
		`ledger_plex_requests_total{app="ledger",outcome="ok",request="item"} 4`,
		`ledger_plex_requests_total{app="ledger",outcome="not_found",request="item"} 1`,
		`ledger_plex_requests_total{app="ledger",outcome="ok",request="accounts"} 1`,
		`ledger_plex_requests_total{app="ledger",outcome="ok",request="devices"} 1`,
		`ledger_plex_requests_total{app="ledger",outcome="ok",request="sessions"} 1`,
		`ledger_plex_requests_total{app="ledger",outcome="ok",request="image"} 1`,
		`ledger_plex_requests_total{app="ledger",outcome="timeout",request="history"} 0`,
		`ledger_plex_request_duration_seconds_count{app="ledger",request="item"} 5`,
		`ledger_plex_reachable{app="ledger"} 1`,
		`ledger_cache_requests_total{app="ledger",cache="images",result="hit"} 1`,
		`ledger_cache_requests_total{app="ledger",cache="images",result="miss"} 1`,
		`ledger_cache_requests_total{app="ledger",cache="now_playing",result="miss"} 1`,
		`ledger_image_cache_items{app="ledger"} 1`,
		`ledger_image_cache_bytes{app="ledger"} `+strconv.Itoa(len(plextest.Picture)),
		`ledger_websocket_clients{app="ledger"} 0`,
		`ledger_websocket_events_dropped_total{app="ledger"} 0`,
		`ledger_pulse_state{app="ledger",state="failed"} 1`,
		`ledger_pulse_state{app="ledger",state="connected"} 0`,
		`beacon_metrics_collect_success{app="ledger",collector="record"} 1`,
		`beacon_metrics_collect_success{app="ledger",collector="database"} 1`,
		`beacon_metrics_collect_success{app="ledger",collector="history"} 1`,
		`beacon_metrics_collect_success{app="ledger",collector="pulse"} 1`,
		`beacon_http_requests_total{app="ledger",method="GET",route="/health",status="200"} 1`,
		`beacon_db_open_connections{app="ledger",db_name="main"} 1`,
	)
	// How many recent plays the second read covers depends on the day the
	// test runs; the first saw all five.
	if n := value(t, body, `ledger_history_plays_seen_total{app="ledger"}`); n < 5 || n > 10 {
		t.Errorf("plays seen = %v; want 5 to 10", n)
	}
	if n := value(t, body, `ledger_database_size_bytes{app="ledger"}`); n < 4096 {
		t.Errorf("database size = %v", n)
	}
	for _, series := range []string{`ledger_history_last_read_timestamp_seconds{app="ledger"}`, `ledger_plex_last_answer_timestamp_seconds{app="ledger"}`} {
		if at := value(t, body, series); at < float64(started) || at > float64(time.Now().Unix()) {
			t.Errorf("%s = %v; want the time of the reads, from %d", series, at, started)
		}
	}
	// Who watched what stays in the API; so do the key, the token and the
	// server's name and address.
	lacks(t, body, apiKey, plextest.Token, e.plex.URL, strings.TrimPrefix(e.plex.URL, "http://"),
		"nas", "Sam", "Dana", "Living Room TV", "Heat", "Slow Horses")
}

// Before anything is set up, what is not known is left out rather than
// shown as 0.
func TestMetrics_NothingSetUp(t *testing.T) {
	body := newEnv(t, middleware.AuthSettings{}).scrape(t)
	has(t, body,
		`ledger_media_server_configured{app="ledger"} 0`,
		`ledger_record_trusted{app="ledger"} 0`,
		`ledger_plays{app="ledger",kind="movie"} 0`,
		`ledger_titles{app="ledger",kind="episode",matched="true"} 0`,
		`ledger_history_reads_total{app="ledger",kind="full",outcome="failed"} 0`,
		`beacon_metrics_collect_success{app="ledger",collector="history"} 1`,
	)
	lacks(t, body, "ledger_plex_reachable{", "ledger_plex_last_answer_timestamp_seconds{", "ledger_history_last_",
		"ledger_oldest_play_", "ledger_newest_play_")
}

func TestMetrics_FailuresShow(t *testing.T) {
	ctx := context.Background()

	t.Run("Plex answers with an error", func(t *testing.T) {
		e := newEnv(t, middleware.AuthSettings{})
		e.connect(t)
		e.plex.Fail = "/status/sessions/history"
		if _, err := e.svc.Read(ctx, false); err == nil {
			t.Fatal("the read worked")
		}
		has(t, e.scrape(t),
			`ledger_history_reads_total{app="ledger",kind="full",outcome="failed"} 1`,
			`ledger_history_last_read_success{app="ledger"} 0`,
			`ledger_record_trusted{app="ledger"} 0`,
			`ledger_history_read_running{app="ledger"} 0`,
			`ledger_plex_requests_total{app="ledger",outcome="http_error",request="history"} 1`,
			`ledger_plex_reachable{app="ledger"} 1`,
		)
	})

	t.Run("Plex is gone", func(t *testing.T) {
		e := newEnv(t, middleware.AuthSettings{})
		e.connect(t)
		e.plex.Close()
		if _, err := e.svc.Read(ctx, false); err == nil {
			t.Fatal("the read worked")
		}
		has(t, e.scrape(t),
			`ledger_plex_requests_total{app="ledger",outcome="unreachable",request="history"} 1`,
			`ledger_plex_reachable{app="ledger"} 0`,
		)
	})

	// Trying a connection in Settings that is refused says nothing about
	// the server in use.
	t.Run("a wrong token is tried", func(t *testing.T) {
		e := newEnv(t, middleware.AuthSettings{})
		if _, err := e.svc.SetServer(ctx, e.plex.URL, "wrong"); err == nil {
			t.Fatal("the wrong token was saved")
		}
		body := e.scrape(t)
		has(t, body, `ledger_plex_requests_total{app="ledger",outcome="unauthorized",request="identify"} 1`)
		lacks(t, body, "ledger_plex_reachable{")
	})
}

// /metrics says how much is watched and when, so it is behind the auth
// middleware like the API. Each way that middleware decides is here.
func TestMetrics_NeedsTheSameAccessAsTheAPI(t *testing.T) {
	old := middleware.PasswordIterations
	middleware.PasswordIterations = 1000
	t.Cleanup(func() { middleware.PasswordIterations = old })
	hash, err := middleware.HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	// A login exists; local addresses need it only in strict mode.
	open := newEnv(t, middleware.AuthSettings{Username: "admin", PasswordHash: hash})
	strict := newEnv(t, middleware.AuthSettings{Required: middleware.AuthEnabled, Username: "admin", PasswordHash: hash})

	login := func(e *env) string {
		req, err := http.NewRequest(http.MethodPost, e.url+"/api/v1/auth/login", strings.NewReader(`{"username":"admin","password":"correct horse battery"}`))
		if err != nil {
			t.Fatal(err)
		}
		code, cookies, body := send(t, req)
		if len(cookies) != 1 {
			t.Fatalf("login = %d %s", code, body)
		}
		return cookies[0].Name + "=" + cookies[0].Value
	}
	const outside = "203.0.113.9"

	for _, c := range []struct {
		name  string
		env   *env
		query string
		hdr   []string
		want  int
	}{
		{"a stranger", open, "", []string{"X-Forwarded-For", outside}, 401},
		{"a stranger claiming to be a browser", open, "", []string{"X-Forwarded-For", outside, "Sec-Fetch-Site", "same-origin"}, 401},
		{"a stranger with a wrong key", open, "", []string{"X-Forwarded-For", outside, "X-Api-Key", "wrong"}, 401},
		{"a stranger with the key", open, "", []string{"X-Forwarded-For", outside, "X-Api-Key", apiKey}, 200},
		// Unlike Pulse, Ledger takes the key in the header only.
		{"a stranger with the key in the address", open, "?apikey=" + apiKey, []string{"X-Forwarded-For", outside}, 401},
		{"a stranger who logged in", open, "", []string{"X-Forwarded-For", outside, "Cookie", login(open)}, 200},
		{"a session used by another site", open, "", []string{"X-Forwarded-For", outside, "Cookie", login(open), "Sec-Fetch-Site", "cross-site"}, 403},
		{"a local scraper", open, "", nil, 200},
		{"a local scraper with a wrong key", open, "", []string{"X-Api-Key", "wrong"}, 401},
		{"a local browser sent by another site", open, "", []string{"Origin", "https://evil.example"}, 403},
		{"a local browser under a public name", open, "", []string{"Host", "rebind.attacker.example"}, 401},
		{"a local scraper, login required", strict, "", nil, 401},
		{"a local scraper with the key, login required", strict, "", []string{"X-Api-Key", apiKey}, 200},
	} {
		code, body := get(t, c.env.url+"/metrics"+c.query, c.hdr...)
		if code != c.want {
			t.Errorf("%s got %d from /metrics; want %d", c.name, code, c.want)
		}
		if shown := strings.Contains(body, "ledger_"); shown != (c.want == 200) {
			t.Errorf("%s: figures shown = %v", c.name, shown)
		}
		if strings.Contains(body, apiKey) {
			t.Errorf("%s: the API key is in the answer", c.name)
		}
	}
}
