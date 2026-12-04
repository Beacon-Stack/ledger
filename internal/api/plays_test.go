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
