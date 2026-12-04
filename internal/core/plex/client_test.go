package plex

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/beacon-stack/tracker/internal/core/plextest"
)

func client(s *plextest.Server) *Client {
	return New(s.URL, plextest.Token, s.Client())
}

func TestCleanURL(t *testing.T) {
	for in, want := range map[string]string{
		"http://192.168.1.6:32400":                     "http://192.168.1.6:32400",
		"http://192.168.1.6:32400/":                    "http://192.168.1.6:32400",
		"http://192.168.1.6:32400/web/index.html#!/":   "http://192.168.1.6:32400",
		"  https://plex.example.com/web  ":             "https://plex.example.com",
		"192.168.1.6:32400":                            "http://192.168.1.6:32400",
		"http://192.168.1.6:32400/?X-Plex-Token=abcde": "http://192.168.1.6:32400",
	} {
		got, err := CleanURL(in)
		if err != nil || got != want {
			t.Errorf("CleanURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "   ", "ftp://plex:32400", "http://"} {
		if got, err := CleanURL(in); err == nil {
			t.Errorf("CleanURL(%q) = %q; want an error", in, got)
		}
	}
}

func TestIdentify(t *testing.T) {
	s := plextest.New(t)
	info, err := client(s).Identify(context.Background())
	if err != nil {
		t.Fatalf("Identify() = %v", err)
	}
	if info.Name != "nas" || info.MachineID != "abc123" {
		t.Errorf("Identify() = %+v", info)
	}

	if _, err := New(s.URL, "wrong", s.Client()).Identify(context.Background()); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("Identify with a wrong token = %v; want ErrUnauthorized", err)
	}
}

// The history is Video elements with a rating key and no ids. A parser
// expecting the Metadata elements of Plex's JSON reads nothing from it and
// reports success, which is how Prism once recorded no plays at all.
func TestHistory_ReadsVideoElements(t *testing.T) {
	s := plextest.New(t)
	s.History = []plextest.Play{
		{HistoryKey: "/status/sessions/history/3", RatingKey: "100", Kind: "movie", Title: "Heat", ViewedAt: 1796086505, AccountID: 1, DeviceID: 4},
		{HistoryKey: "/status/sessions/history/2", RatingKey: "3158", Kind: "episode", Title: "Work Drinks", ShowTitle: "Slow Horses", Season: 1, Episode: 2, ViewedAt: 1795230025, AccountID: 2, DeviceID: 7},
		{HistoryKey: "/status/sessions/history/1", RatingKey: "50", Kind: "track", Title: "A Song", ViewedAt: 1790000000, AccountID: 1, DeviceID: 4},
	}

	plays, err := client(s).History(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("History() = %v", err)
	}
	if len(plays) != 2 {
		t.Fatalf("got %d plays, want the movie and the episode: %+v", len(plays), plays)
	}
	m, e := plays[0], plays[1]
	if m.Kind != "movie" || m.RatingKey != "100" || m.Title != "Heat" || m.AccountID != 1 || m.DeviceID != 4 ||
		m.HistoryKey != "/status/sessions/history/3" || !m.WatchedAt.Equal(time.Unix(1796086505, 0)) {
		t.Errorf("movie play = %+v", m)
	}
	if e.Kind != "episode" || e.ShowTitle != "Slow Horses" || e.Season != 1 || e.Episode != 2 || e.AccountID != 2 {
		t.Errorf("episode play = %+v", e)
	}
}

func TestHistory_Since(t *testing.T) {
	s := plextest.New(t)
	s.History = []plextest.Play{
		{HistoryKey: "/h/2", RatingKey: "100", Kind: "movie", Title: "New", ViewedAt: 2000},
		{HistoryKey: "/h/1", RatingKey: "101", Kind: "movie", Title: "Old", ViewedAt: 1000},
	}
	plays, err := client(s).History(context.Background(), time.Unix(1500, 0))
	if err != nil {
		t.Fatalf("History() = %v", err)
	}
	if len(plays) != 1 || plays[0].Title != "New" {
		t.Errorf("History(since 1500) = %+v; want only the newer play", plays)
	}
}

func TestHistory_ReadsEveryPage(t *testing.T) {
	s := plextest.New(t)
	const n = pageSize*2 + 7
	for i := n; i > 0; i-- {
		s.History = append(s.History, plextest.Play{
			HistoryKey: fmt.Sprintf("/h/%d", i), RatingKey: "100", Kind: "movie", Title: "Heat", ViewedAt: int64(i),
		})
	}
	plays, err := client(s).History(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("History() = %v", err)
	}
	if len(plays) != n {
		t.Fatalf("got %d plays; want all %d", len(plays), n)
	}
	if got := s.Count("/status/sessions/history/all"); got != 3 {
		t.Errorf("history requests = %d; want 3 pages", got)
	}
}

func TestItem(t *testing.T) {
	s := plextest.New(t)
	s.Items["100"] = plextest.MovieItem("100", "Heat", 1995, 949)
	s.Items["3158"] = plextest.EpisodeItem("3158", "3140", "Slow Horses", "Work Drinks", 1, 2, 3485337)
	s.Items["3140"] = plextest.ShowItem("3140", "Slow Horses", 95480)
	s.Items["200"] = `<MediaContainer size="1"><Video ratingKey="200" type="movie" title="Old Agent" guid="com.plexapp.agents.themoviedb://603?lang=en" /></MediaContainer>`
	c := client(s)
	ctx := context.Background()

	movie, err := c.Item(ctx, "100")
	if err != nil {
		t.Fatalf("Item(movie) = %v", err)
	}
	if movie.Kind != "movie" || movie.Title != "Heat" || movie.Year != 1995 || movie.TMDBID != 949 ||
		movie.IMDBID != "tt0000001" || movie.TVDBID != 555 || movie.Duration != 2*time.Hour {
		t.Errorf("movie = %+v", movie)
	}

	ep, err := c.Item(ctx, "3158")
	if err != nil {
		t.Fatalf("Item(episode) = %v", err)
	}
	if ep.Kind != "episode" || ep.ShowTitle != "Slow Horses" || ep.ShowRatingKey != "3140" || ep.Season != 1 || ep.Episode != 2 || ep.TMDBID != 3485337 {
		t.Errorf("episode = %+v", ep)
	}

	show, err := c.Item(ctx, "3140")
	if err != nil {
		t.Fatalf("Item(show) = %v", err)
	}
	if show.Kind != "show" || show.TMDBID != 95480 {
		t.Errorf("show = %+v", show)
	}

	if old, err := c.Item(ctx, "200"); err != nil || old.TMDBID != 603 {
		t.Errorf("Item(old agent) = %+v, %v; want TMDB id 603 from the guid attribute", old, err)
	}

	if _, err := c.Item(ctx, "999"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Item(gone) = %v; want ErrNotFound", err)
	}
}

// A rating key goes into the request path, so only a number is accepted.
func TestItem_RejectsKeysThatAreNotNumbers(t *testing.T) {
	s := plextest.New(t)
	for _, key := range []string{"", "../accounts", "100?x=1", "10/0", "abc"} {
		if _, err := client(s).Item(context.Background(), key); err == nil {
			t.Errorf("Item(%q) succeeded; want it refused", key)
		}
	}
	if got := s.Count("/accounts"); got != 0 {
		t.Errorf("a refused key still reached the server (%d requests to /accounts)", got)
	}
}

func TestAccountsAndDevices(t *testing.T) {
	s := plextest.New(t)
	accounts, err := client(s).Accounts(context.Background())
	if err != nil || len(accounts) != 3 || accounts[1] != (Account{ID: 1, Name: "Sam"}) {
		t.Errorf("Accounts() = %+v, %v", accounts, err)
	}
	devices, err := client(s).Devices(context.Background())
	if err != nil || len(devices) != 2 || devices[0] != (Device{ID: 4, Name: "Living Room TV", Platform: "Android"}) {
		t.Errorf("Devices() = %+v, %v", devices, err)
	}
}
