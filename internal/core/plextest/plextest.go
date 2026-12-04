// Package plextest is a fake Plex Media Server for tests. Its answers
// have the shape a real server's have: the history is Video elements
// carrying a rating key and no ids; ids come from the item's own page.
package plextest

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Token is the token the fake server accepts.
const Token = "test-token"

// Play is one history entry.
type Play struct {
	HistoryKey string // e.g. "/status/sessions/history/4"
	RatingKey  string
	Kind       string // movie, episode, track
	Title      string
	ShowTitle  string
	Season     int
	Episode    int
	ViewedAt   int64
	AccountID  int64
	DeviceID   int64
}

// Item is one library item's page. XML is the full MediaContainer body.
type Item struct {
	XML string
}

// Server is the fake. Change its fields between requests under Lock.
type Server struct {
	*httptest.Server

	mu sync.Mutex
	// History is newest first, as Plex sends it.
	History []Play
	// Items maps rating key to its page; a key not here answers 404.
	Items map[string]string
	// Fail makes every request to a path with this prefix answer 500.
	Fail string
	// Requests counts requests by path.
	Requests map[string]int
	// Sessions is the body of the now-playing answer, between the
	// MediaContainer tags.
	Sessions string
	// Pictures lists the picture paths asked for, in order.
	Pictures []string
}

// Picture is what the fake answers every picture request with.
var Picture = []byte("\x89PNG\r\n\x1a\nfake")

// Lock guards changes to the fake's fields.
func (s *Server) Lock()   { s.mu.Lock() }
func (s *Server) Unlock() { s.mu.Unlock() }

// Count returns how many requests a path has had.
func (s *Server) Count(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Requests[path]
}

// MovieItem returns the page for a movie.
func MovieItem(key, title string, year, tmdb int) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<MediaContainer size="1">
<Video ratingKey="%s" key="/library/metadata/%s" guid="plex://movie/abc" type="movie" title="%s" year="%d" duration="7200000" thumb="/library/metadata/%s/thumb/1700000001" art="/library/metadata/%s/art/1700000001">
<Guid id="imdb://tt0000001" />
<Guid id="tmdb://%d" />
<Guid id="tvdb://555" />
</Video>
</MediaContainer>`, key, key, title, year, key, key, tmdb)
}

// EpisodeItem returns the page for an episode of the show at showKey.
func EpisodeItem(key, showKey, show, title string, season, episode, tmdb int) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<MediaContainer size="1">
<Video ratingKey="%s" parentRatingKey="9" grandparentRatingKey="%s" guid="plex://episode/abc" type="episode" title="%s" grandparentTitle="%s" parentTitle="Season %d" index="%d" parentIndex="%d" year="2022" duration="2912163" thumb="/library/metadata/%s/thumb/1700000002" art="/library/metadata/%s/art/1700000003" grandparentThumb="/library/metadata/%s/thumb/1700000003" grandparentArt="/library/metadata/%s/art/1700000003">
<Guid id="imdb://tt0000002" />
<Guid id="tmdb://%d" />
</Video>
</MediaContainer>`, key, showKey, title, show, season, episode, season, key, showKey, showKey, showKey, tmdb)
}

// ShowItem returns the page for a show.
func ShowItem(key, title string, tmdb int) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<MediaContainer size="1">
<Directory ratingKey="%s" guid="plex://show/abc" type="show" title="%s" year="2022">
<Guid id="tmdb://%d" />
</Directory>
</MediaContainer>`, key, title, tmdb)
}

// New starts a fake server holding two accounts (1 "Sam", 2 "Dana") and
// two devices (4 "Living Room TV", 7 "Phone").
func New(t *testing.T) *Server {
	t.Helper()
	s := &Server{Items: map[string]string{}, Requests: map[string]int{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Requests[r.URL.Path]++

	if r.Header.Get("X-Plex-Token") != Token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if s.Fail != "" && strings.HasPrefix(r.URL.Path, s.Fail) {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/xml")

	switch {
	case r.URL.Path == "/":
		fmt.Fprint(w, `<MediaContainer size="0" friendlyName="nas" machineIdentifier="abc123" version="1.43.5">
</MediaContainer>`)

	case r.URL.Path == "/accounts":
		fmt.Fprint(w, `<MediaContainer size="3" identifier="com.plexapp.system.accounts">
<Account id="0" key="/accounts/0" name="" />
<Account id="1" key="/accounts/1" name="Sam" thumb="https://plex.tv/users/x/avatar" />
<Account id="2" key="/accounts/2" name="Dana" />
</MediaContainer>`)

	case r.URL.Path == "/devices":
		fmt.Fprint(w, `<MediaContainer size="2" identifier="com.plexapp.system.devices">
<Device id="4" name="Living Room TV" platform="Android" clientIdentifier="c4" createdAt="1772669024" />
<Device id="7" name="Phone" platform="iOS" clientIdentifier="c7" createdAt="1776739103" />
</MediaContainer>`)

	case r.URL.Path == "/status/sessions":
		fmt.Fprintf(w, "<MediaContainer>%s</MediaContainer>", s.Sessions)

	case r.URL.Path == "/photo/:/transcode":
		s.Pictures = append(s.Pictures, r.URL.Query().Get("url")+"@"+r.URL.Query().Get("width")+"x"+r.URL.Query().Get("height"))
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(Picture)

	case r.URL.Path == "/status/sessions/history/all":
		s.history(w, r)

	case strings.HasPrefix(r.URL.Path, "/library/metadata/"):
		body, ok := s.Items[strings.TrimPrefix(r.URL.Path, "/library/metadata/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		fmt.Fprint(w, body)

	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	var since int64
	if v := r.URL.Query().Get("viewedAt>"); v != "" {
		since, _ = strconv.ParseInt(v, 10, 64)
	}
	var matching []Play
	for _, p := range s.History {
		if p.ViewedAt >= since {
			matching = append(matching, p)
		}
	}
	start, _ := strconv.Atoi(r.Header.Get("X-Plex-Container-Start"))
	size, err := strconv.Atoi(r.Header.Get("X-Plex-Container-Size"))
	if err != nil {
		size = len(matching)
	}
	if start > len(matching) {
		start = len(matching)
	}
	page := matching[start:]
	if len(page) > size {
		page = page[:size]
	}

	fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<MediaContainer size="%d" totalSize="%d" offset="%d">
`, len(page), len(matching), start)
	for _, p := range page {
		el := "Video"
		if p.Kind == "track" {
			el = "Track"
		}
		fmt.Fprintf(w, `<%s historyKey="%s" key="/library/metadata/%s" ratingKey="%s" librarySectionID="1" title="%s" type="%s" viewedAt="%d" accountID="%d" deviceID="%d"`,
			el, p.HistoryKey, p.RatingKey, p.RatingKey, p.Title, p.Kind, p.ViewedAt, p.AccountID, p.DeviceID)
		if p.Kind == "episode" {
			fmt.Fprintf(w, ` grandparentTitle="%s" index="%d" parentIndex="%d"`, p.ShowTitle, p.Episode, p.Season)
		}
		fmt.Fprint(w, " />\n")
	}
	fmt.Fprint(w, "</MediaContainer>")
}
