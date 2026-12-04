package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/beacon-stack/tracker/internal/core/plextest"
)

func keyHeader() map[string]string {
	return map[string]string{"X-Api-Key": routerTestKey, "Content-Type": "application/json"}
}

// The token is written once and never read back through the API.
func TestServer_NeverReturnsTheToken(t *testing.T) {
	e := newTestEnv(t, routerTestKey)
	plex := plextest.New(t)
	e.plays.SetHTTPClient(plex.Client())

	resp, body := e.do(t, "PUT", "/api/v1/server", keyHeader(),
		`{"url":"`+plex.URL+`/web/index.html","token":"`+plextest.Token+`"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /server = %d: %s", resp.StatusCode, body)
	}
	_, got := e.do(t, "GET", "/api/v1/server", keyHeader(), "")
	for name, b := range map[string]string{"PUT": body, "GET": got} {
		if strings.Contains(b, plextest.Token) {
			t.Fatalf("%s /server returned the token: %s", name, b)
		}
	}
	var s struct {
		Configured bool   `json:"configured"`
		TokenSet   bool   `json:"token_set"`
		URL        string `json:"url"`
		Name       string `json:"name"`
	}
	if err := json.Unmarshal([]byte(got), &s); err != nil {
		t.Fatal(err)
	}
	if !s.Configured || !s.TokenSet || s.URL != plex.URL || s.Name != "nas" {
		t.Errorf("GET /server = %+v", s)
	}
}

func TestServer_RefusesAConnectionThatDoesNotWork(t *testing.T) {
	e := newTestEnv(t, routerTestKey)
	plex := plextest.New(t)
	e.plays.SetHTTPClient(plex.Client())

	resp, body := e.do(t, "PUT", "/api/v1/server", keyHeader(), `{"url":"`+plex.URL+`","token":"wrong-token"}`)
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, "refused the token") {
		t.Fatalf("PUT /server with a wrong token = %d: %s", resp.StatusCode, body)
	}
	if strings.Contains(body, "wrong-token") {
		t.Fatal("the refusal echoes the token")
	}
	if resp, _ := e.do(t, "POST", "/api/v1/server/read", keyHeader(), ""); resp.StatusCode != http.StatusConflict {
		t.Fatalf("POST /server/read with no server = %d; want 409", resp.StatusCode)
	}
}

func TestPlays_ListAndCoverage(t *testing.T) {
	e := newTestEnv(t, routerTestKey)
	plex := plextest.New(t)
	e.plays.SetHTTPClient(plex.Client())
	plex.Items["100"] = plextest.MovieItem("100", "Heat", 1995, 949)
	plex.History = []plextest.Play{
		{HistoryKey: "/h/1", RatingKey: "100", Kind: "movie", Title: "Heat", ViewedAt: 1796086505, AccountID: 1, DeviceID: 4},
	}

	_, cov := e.do(t, "GET", "/api/v1/coverage", keyHeader(), "")
	if !strings.Contains(cov, `"trusted":false`) || !strings.Contains(cov, "no media server") {
		t.Fatalf("coverage with no server: %s", cov)
	}

	if resp, body := e.do(t, "PUT", "/api/v1/server", keyHeader(), `{"url":"`+plex.URL+`","token":"`+plextest.Token+`"}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /server = %d: %s", resp.StatusCode, body)
	}
	if _, err := e.plays.Read(context.Background(), true); err != nil {
		t.Fatal(err)
	}

	_, body := e.do(t, "GET", "/api/v1/plays?kind=movie&q=hea", keyHeader(), "")
	var list struct {
		Plays []struct {
			Title      string `json:"title"`
			PersonName string `json:"person_name"`
			TMDBID     int64  `json:"tmdb_id"`
			WatchedAt  string `json:"watched_at"`
			PlayerName string `json:"player_name"`
		} `json:"plays"`
		Total int64 `json:"total"`
	}
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	if list.Total != 1 || len(list.Plays) != 1 {
		t.Fatalf("GET /plays = %s", body)
	}
	if p := list.Plays[0]; p.Title != "Heat" || p.PersonName != "Sam" || p.TMDBID != 949 || p.PlayerName != "Living Room TV" || p.WatchedAt != "2026-12-01T00:55:05Z" {
		t.Errorf("play = %+v", p)
	}

	if resp, body := e.do(t, "GET", "/api/v1/plays?kind=song", keyHeader(), ""); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("GET /plays?kind=song = %d; want 422: %s", resp.StatusCode, body)
	}

	_, people := e.do(t, "GET", "/api/v1/people", keyHeader(), "")
	if !strings.Contains(people, `"name":"Sam"`) || !strings.Contains(people, `"plays":1`) {
		t.Errorf("GET /people = %s", people)
	}
	_, cov = e.do(t, "GET", "/api/v1/coverage", keyHeader(), "")
	if !strings.Contains(cov, `"trusted":true`) || !strings.Contains(cov, `"plays":1`) {
		t.Errorf("coverage after a read: %s", cov)
	}
}

func TestStatsAndImage(t *testing.T) {
	e := newTestEnv(t, routerTestKey)
	plex := plextest.New(t)
	e.plays.SetHTTPClient(plex.Client())
	plex.Items["100"] = plextest.MovieItem("100", "Heat", 1995, 949)
	plex.History = []plextest.Play{
		{HistoryKey: "/h/1", RatingKey: "100", Kind: "movie", Title: "Heat", ViewedAt: 1796086505, AccountID: 1, DeviceID: 4},
	}
	if resp, body := e.do(t, "PUT", "/api/v1/server", keyHeader(), `{"url":"`+plex.URL+`","token":"`+plextest.Token+`"}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /server = %d: %s", resp.StatusCode, body)
	}
	if _, err := e.plays.Read(context.Background(), true); err != nil {
		t.Fatal(err)
	}

	_, body := e.do(t, "GET", "/api/v1/stats?tz=America/New_York", keyHeader(), "")
	var st struct {
		From  string `json:"from"`
		Total struct {
			Plays   int `json:"plays"`
			Minutes int `json:"minutes"`
		} `json:"total"`
		Weekdays []struct {
			Movies struct{ Plays int } `json:"movies"`
		} `json:"weekdays"`
		Hours []struct {
			Movies struct{ Plays int } `json:"movies"`
		} `json:"hours"`
		TopMovies []struct {
			Key    string `json:"key"`
			Title  string `json:"title"`
			Poster string `json:"poster"`
		} `json:"top_movies"`
	}
	if err := json.Unmarshal([]byte(body), &st); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	// 00:55 UTC on 1 December is 19:55 on Monday 30 November in New York.
	if st.From != "2026-11-30" || st.Total.Plays != 1 || st.Total.Minutes != 120 ||
		len(st.Weekdays) != 7 || st.Weekdays[0].Movies.Plays != 1 || len(st.Hours) != 24 || st.Hours[19].Movies.Plays != 1 {
		t.Errorf("stats = %s", body)
	}
	if len(st.TopMovies) != 1 || st.TopMovies[0].Title != "Heat" {
		t.Fatalf("top movies = %s", body)
	}

	// The play is on Monday evening in New York and on Tuesday in UTC;
	// the list behind a column uses the zone the chart was drawn in.
	if _, body := e.do(t, "GET", "/api/v1/stats/plays?weekday=0&tz=America/New_York", keyHeader(), ""); !strings.Contains(body, `"title":"Heat"`) {
		t.Errorf("Monday in New York: %s", body)
	}
	if _, body := e.do(t, "GET", "/api/v1/stats/plays?weekday=0", keyHeader(), ""); !strings.Contains(body, `"plays":[]`) {
		t.Errorf("Monday in UTC: %s", body)
	}
	if _, body := e.do(t, "GET", "/api/v1/stats/plays?hour=19&tz=America/New_York", keyHeader(), ""); !strings.Contains(body, `"person_name":"Sam"`) {
		t.Errorf("seven in the evening: %s", body)
	}
	if _, body := e.do(t, "GET", "/api/v1/stats/plays?bucket=2026-11-30&tz=America/New_York", keyHeader(), ""); !strings.Contains(body, `"title":"Heat"`) {
		t.Errorf("30 November: %s", body)
	}
	if resp, _ := e.do(t, "GET", "/api/v1/stats/plays", keyHeader(), ""); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("GET /stats/plays with no column = %d; want 422", resp.StatusCode)
	}

	if resp, body := e.do(t, "GET", "/api/v1/movies/"+st.TopMovies[0].Key, keyHeader(), ""); resp.StatusCode != http.StatusOK || !strings.Contains(body, `"person_name":"Sam"`) {
		t.Errorf("GET /movies/{id} = %d: %s", resp.StatusCode, body)
	}
	if resp, _ := e.do(t, "GET", "/api/v1/shows/300", keyHeader(), ""); resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET /shows/300 = %d; want 404", resp.StatusCode)
	}

	resp, img := e.do(t, "GET", "/api/v1/image?size=poster&path="+st.TopMovies[0].Poster, keyHeader(), "")
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" || img != string(plextest.Picture) {
		t.Errorf("GET /image = %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if resp, _ := e.do(t, "GET", "/api/v1/image?size=poster&path=/accounts", keyHeader(), ""); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("GET /image for another path = %d; want 400", resp.StatusCode)
	}

	if resp, body := e.do(t, "GET", "/api/v1/now", keyHeader(), ""); resp.StatusCode != http.StatusOK || !strings.Contains(body, `"playing":[]`) {
		t.Errorf("GET /now = %d: %s", resp.StatusCode, body)
	}
	if strings.Contains(body, plextest.Token) {
		t.Error("the token is in an answer")
	}
}
