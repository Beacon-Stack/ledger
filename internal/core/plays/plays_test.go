package plays

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/beacon-stack/tracker/internal/core/plextest"
	"github.com/beacon-stack/tracker/internal/testutil"
)

// env is a Service wired to a fake Plex server that holds one movie and
// one show with two episodes.
type env struct {
	svc  *Service
	plex *plextest.Server
	now  time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{plex: plextest.New(t), now: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	e.svc = New(testutil.DB(t), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	e.svc.SetHTTPClient(e.plex.Client())
	e.svc.now = func() time.Time { return e.now }

	e.plex.Items["100"] = plextest.MovieItem("100", "Heat", 1995, 949)
	e.plex.Items["301"] = plextest.EpisodeItem("301", "300", "Slow Horses", "Failure's Contagious", 1, 1, 7001)
	e.plex.Items["302"] = plextest.EpisodeItem("302", "300", "Slow Horses", "Work Drinks", 1, 2, 7002)
	e.plex.Items["300"] = plextest.ShowItem("300", "Slow Horses", 95480)
	return e
}

func (e *env) connect(t *testing.T) {
	t.Helper()
	if _, err := e.svc.SetServer(context.Background(), e.plex.URL, plextest.Token); err != nil {
		t.Fatalf("SetServer() = %v", err)
	}
}

func (e *env) read(t *testing.T, full bool) ReadResult {
	t.Helper()
	res, err := e.svc.Read(context.Background(), full)
	if err != nil {
		t.Fatalf("Read() = %v", err)
	}
	return res
}

func (e *env) list(t *testing.T, f Filter) []Play {
	t.Helper()
	plays, _, err := e.svc.List(context.Background(), f)
	if err != nil {
		t.Fatalf("List() = %v", err)
	}
	return plays
}

// at returns a Unix time some hours before the env's clock.
func (e *env) at(hoursAgo int) int64 {
	return e.now.Add(-time.Duration(hoursAgo) * time.Hour).Unix()
}

func (e *env) threePlays() {
	e.plex.Lock()
	defer e.plex.Unlock()
	e.plex.History = []plextest.Play{
		{HistoryKey: "/h/3", RatingKey: "302", Kind: "episode", Title: "Work Drinks", ShowTitle: "Slow Horses", Season: 1, Episode: 2, ViewedAt: e.at(10), AccountID: 2, DeviceID: 7},
		{HistoryKey: "/h/2", RatingKey: "301", Kind: "episode", Title: "Failure's Contagious", ShowTitle: "Slow Horses", Season: 1, Episode: 1, ViewedAt: e.at(20), AccountID: 2, DeviceID: 7},
		{HistoryKey: "/h/1", RatingKey: "100", Kind: "movie", Title: "Heat", ViewedAt: e.at(30), AccountID: 1, DeviceID: 4},
	}
}

func TestSetServer(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	if s, err := e.svc.GetServer(ctx); err != nil || s.Configured {
		t.Fatalf("GetServer() before setup = %+v, %v", s, err)
	}

	var invalid InvalidServerError
	if _, err := e.svc.SetServer(ctx, e.plex.URL, "wrong"); !errors.As(err, &invalid) || !strings.Contains(invalid.Reason, "refused the token") {
		t.Fatalf("SetServer with a wrong token = %v", err)
	}
	if _, err := e.svc.SetServer(ctx, e.plex.URL, ""); !errors.As(err, &invalid) {
		t.Fatalf("first SetServer without a token = %v; want it refused", err)
	}
	if s, _ := e.svc.GetServer(ctx); s.Configured {
		t.Fatal("a refused connection was saved")
	}

	// Pasted from the browser's address bar.
	s, err := e.svc.SetServer(ctx, e.plex.URL+"/web/index.html#!/", plextest.Token)
	if err != nil {
		t.Fatalf("SetServer() = %v", err)
	}
	if !s.Configured || s.Name != "nas" || s.URL != e.plex.URL {
		t.Errorf("saved server = %+v", s)
	}

	// An empty token keeps the stored one.
	if _, err := e.svc.SetServer(ctx, e.plex.URL, ""); err != nil {
		t.Fatalf("SetServer keeping the token = %v", err)
	}
	e.threePlays()
	if res := e.read(t, true); res.Added != 3 {
		t.Fatalf("read after keeping the token added %d plays; want 3", res.Added)
	}
}

func TestRead_NoServer(t *testing.T) {
	e := newEnv(t)
	if _, err := e.svc.Read(context.Background(), true); !errors.Is(err, ErrNoServer) {
		t.Fatalf("Read() with no server = %v; want ErrNoServer", err)
	}
}

func TestRead_StoresWhoWatchedWhatOnWhat(t *testing.T) {
	e := newEnv(t)
	e.connect(t)
	e.threePlays()

	res := e.read(t, false)
	if !res.Full || res.Seen != 3 || res.Added != 3 {
		t.Fatalf("first read = %+v; want a full read adding 3", res)
	}

	plays := e.list(t, Filter{})
	if len(plays) != 3 {
		t.Fatalf("got %d plays", len(plays))
	}
	ep := plays[0] // newest first
	if ep.Kind != "episode" || ep.Title != "Work Drinks" || ep.ShowTitle != "Slow Horses" || ep.Season != 1 || ep.Episode != 2 ||
		ep.TMDBID != 7002 || ep.ShowTMDBID != 95480 || !ep.Matched ||
		ep.PersonName != "Dana" || ep.PlayerName != "Phone" || ep.PlayerPlatform != "iOS" {
		t.Errorf("episode play = %+v", ep)
	}
	movie := plays[2]
	if movie.Kind != "movie" || movie.Title != "Heat" || movie.Year != 1995 || movie.TMDBID != 949 ||
		movie.PersonName != "Sam" || movie.PlayerName != "Living Room TV" || !movie.WatchedAt.Equal(time.Unix(e.at(30), 0)) {
		t.Errorf("movie play = %+v", movie)
	}

	// The show is looked up once for both of its episodes.
	if got := e.plex.Count("/library/metadata/300"); got != 1 {
		t.Errorf("show lookups = %d; want 1", got)
	}
}

func TestRead_TwiceAddsNothing(t *testing.T) {
	e := newEnv(t)
	e.connect(t)
	e.threePlays()
	e.read(t, true)

	lookups := e.plex.Count("/library/metadata/100")
	if res := e.read(t, true); res.Seen != 3 || res.Added != 0 {
		t.Fatalf("second read = %+v; want 3 seen, 0 added", res)
	}
	if got := len(e.list(t, Filter{})); got != 3 {
		t.Fatalf("plays after reading twice = %d; want 3", got)
	}
	if got := e.plex.Count("/library/metadata/100"); got != lookups {
		t.Errorf("a title already on record was looked up again")
	}
}

// An ordinary read asks only for recent plays. One that arrives in the
// history late, with an older time, is picked up by the next full read.
func TestRead_FullReadFindsWhatAnOrdinaryReadMissed(t *testing.T) {
	e := newEnv(t)
	e.connect(t)
	e.threePlays()
	e.read(t, true)

	e.now = e.now.Add(48 * time.Hour)
	e.plex.Lock()
	e.plex.History = append([]plextest.Play{
		{HistoryKey: "/h/5", RatingKey: "100", Kind: "movie", Title: "Heat", ViewedAt: e.at(1), AccountID: 2, DeviceID: 7},
	}, e.plex.History...)
	// Synced from an offline device: old time, new entry.
	e.plex.History = append(e.plex.History,
		plextest.Play{HistoryKey: "/h/4", RatingKey: "100", Kind: "movie", Title: "Heat", ViewedAt: e.at(24 * 60), AccountID: 1, DeviceID: 4})
	e.plex.Unlock()

	if res := e.read(t, false); res.Full || res.Added != 1 {
		t.Fatalf("ordinary read = %+v; want only the recent play", res)
	}
	if res := e.read(t, true); res.Added != 1 {
		t.Fatalf("full read = %+v; want the late entry added", res)
	}
	if got := len(e.list(t, Filter{})); got != 5 {
		t.Fatalf("plays = %d; want 5", got)
	}
}

// A play of something since deleted from the server is kept, with what
// the history says about it.
func TestRead_KeepsPlaysOfDeletedItems(t *testing.T) {
	e := newEnv(t)
	e.connect(t)
	e.plex.Lock()
	e.plex.History = []plextest.Play{
		{HistoryKey: "/h/2", RatingKey: "777", Kind: "episode", Title: "Pilot", ShowTitle: "Cancelled Show", Season: 1, Episode: 1, ViewedAt: e.at(5), AccountID: 1, DeviceID: 4},
		{HistoryKey: "/h/1", RatingKey: "", Kind: "movie", Title: "Forgotten", ViewedAt: e.at(9), AccountID: 1, DeviceID: 4},
	}
	e.plex.Unlock()

	if res := e.read(t, true); res.Added != 2 {
		t.Fatalf("read = %+v; want both plays kept", res)
	}
	plays := e.list(t, Filter{})
	if p := plays[0]; p.Matched || p.Title != "Pilot" || p.ShowTitle != "Cancelled Show" || p.Season != 1 || p.Episode != 1 || p.TMDBID != 0 {
		t.Errorf("deleted episode = %+v", p)
	}
	if p := plays[1]; p.Matched || p.Title != "Forgotten" {
		t.Errorf("forgotten movie = %+v", p)
	}
}

// When the server cannot answer for an item (as opposed to no longer
// having it), the read fails rather than storing the play without its
// details, and the next read stores it properly.
func TestRead_FailureIsRecordedAndRetried(t *testing.T) {
	e := newEnv(t)
	e.connect(t)
	e.threePlays()
	ctx := context.Background()

	e.plex.Lock()
	e.plex.Fail = "/library/metadata/"
	e.plex.Unlock()
	if _, err := e.svc.Read(ctx, true); err == nil {
		t.Fatal("Read() succeeded while item lookups were failing")
	}
	srv, _ := e.svc.GetServer(ctx)
	if srv.LastReadOK || srv.LastError == "" || srv.LastReadAt.IsZero() {
		t.Errorf("after a failed read the server row = %+v", srv)
	}
	if c, _ := e.svc.Coverage(ctx); c.Trusted || !strings.Contains(c.Reason, "failed") {
		t.Errorf("coverage after a failed read = %+v", c)
	}

	e.plex.Lock()
	e.plex.Fail = ""
	e.plex.Unlock()
	// Not asked to be full, but the last read failed, so it is.
	if res := e.read(t, false); !res.Full || res.Added != 3 {
		t.Fatalf("read after the failure = %+v; want a full read adding 3", res)
	}
	for _, p := range e.list(t, Filter{}) {
		if !p.Matched {
			t.Errorf("%q was stored without its details", p.Title)
		}
	}
}

func TestRead_NeverStoresOrReportsTheToken(t *testing.T) {
	e := newEnv(t)
	e.connect(t)
	e.threePlays()
	e.plex.Lock()
	e.plex.Fail = "/status/"
	e.plex.Unlock()

	_, err := e.svc.Read(context.Background(), true)
	if err == nil {
		t.Fatal("Read() succeeded while the history was failing")
	}
	srv, _ := e.svc.GetServer(context.Background())
	if strings.Contains(err.Error(), plextest.Token) || strings.Contains(srv.LastError, plextest.Token) {
		t.Fatal("the token appears in an error")
	}
}

func TestList_Filters(t *testing.T) {
	e := newEnv(t)
	e.connect(t)
	e.threePlays()
	e.read(t, true)
	ctx := context.Background()

	people, err := e.svc.People(ctx)
	if err != nil || len(people) != 2 {
		t.Fatalf("People() = %+v, %v", people, err)
	}
	dana, sam := people[0], people[1]
	if dana.Name != "Dana" || dana.Plays != 2 || sam.Name != "Sam" || sam.Plays != 1 || sam.LastWatchedAt.IsZero() {
		t.Errorf("people = %+v", people)
	}

	if got := e.list(t, Filter{PersonID: sam.ID}); len(got) != 1 || got[0].Title != "Heat" {
		t.Errorf("Sam's plays = %+v", got)
	}
	if got := e.list(t, Filter{Kind: "episode"}); len(got) != 2 {
		t.Errorf("episode plays = %d; want 2", len(got))
	}
	if got := e.list(t, Filter{Search: "slow"}); len(got) != 2 {
		t.Errorf("plays matching the show name = %d; want 2", len(got))
	}
	if got := e.list(t, Filter{Search: "100%"}); len(got) != 0 {
		t.Errorf("a search for text that is in no title matched %d plays", len(got))
	}

	page, total, err := e.svc.List(ctx, Filter{Page: 2, PerPage: 2})
	if err != nil || total != 3 || len(page) != 1 || page[0].Title != "Heat" {
		t.Errorf("page 2 of 2 per page = %+v, total %d, %v", page, total, err)
	}
}

func TestCoverage(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	c, err := e.svc.Coverage(ctx)
	if err != nil || c.Trusted || !strings.Contains(c.Reason, "no media server") {
		t.Fatalf("coverage with no server = %+v, %v", c, err)
	}

	e.connect(t)
	if c, _ := e.svc.Coverage(ctx); c.Trusted || !strings.Contains(c.Reason, "not been read yet") {
		t.Fatalf("coverage before the first read = %+v", c)
	}

	e.threePlays()
	e.read(t, true)
	c, _ = e.svc.Coverage(ctx)
	if !c.Trusted || c.Reason != "" || c.Plays != 3 || !c.Since.Equal(time.Unix(e.at(30), 0)) {
		t.Fatalf("coverage after a good read = %+v", c)
	}

	e.now = e.now.Add(staleAfter + time.Hour)
	if c, _ := e.svc.Coverage(ctx); c.Trusted {
		t.Fatalf("coverage is still trusted %v after the last read", staleAfter+time.Hour)
	}
}
