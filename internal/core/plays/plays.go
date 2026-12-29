// Package plays keeps the record of what was played: it holds the media
// server's connection, reads the server's history into the database, and
// answers questions about it.
package plays

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/beacon-stack/ledger/internal/core/plex"
	dbgen "github.com/beacon-stack/ledger/internal/db/generated"
	"github.com/beacon-stack/ledger/internal/events"
)

// ErrNoServer is returned when no media server has been set up.
var ErrNoServer = errors.New("no media server is set up")

// staleAfter is how old the last successful read may be before the record
// stops counting as up to date.
const staleAfter = 48 * time.Hour

// readOverlap is how far before the last read an ordinary read starts
// again, so a play the server recorded late is not missed.
const readOverlap = 6 * time.Hour

// Service is the play record.
type Service struct {
	q      dbgen.Querier
	bus    *events.Bus
	logger *slog.Logger
	// httpClient reaches the media server; nil uses the Plex client's
	// own. Tests point it at a fake server.
	httpClient *http.Client
	now        func() time.Time

	// readMu lets one read run at a time: two at once would look up and
	// insert the same titles.
	readMu sync.Mutex

	images imageCache
	live   nowCache

	// metrics is set by Instrument; nil counts nothing.
	metrics *serviceMetrics
}

// New creates a Service. bus may be nil.
func New(db *sql.DB, bus *events.Bus, logger *slog.Logger) *Service {
	return &Service{q: dbgen.New(db), bus: bus, logger: logger, now: time.Now}
}

// SetHTTPClient replaces the client used to reach the media server.
func (s *Service) SetHTTPClient(c *http.Client) { s.httpClient = c }

// plexClient returns a client for the media server whose requests are
// counted.
func (s *Service) plexClient(url, token string) *plex.Client {
	c := plex.New(url, token, s.httpClient)
	c.SetObserver(s.metrics.plexRequest)
	return c
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func parseStamp(v string) time.Time {
	t, _ := time.Parse(time.RFC3339, v)
	return t
}

// Server is the media server connection and how its last read went. The
// token is never part of it.
type Server struct {
	Configured     bool
	Name           string
	URL            string
	LastReadAt     time.Time
	LastReadOK     bool
	LastError      string
	LastFullReadAt time.Time
}

func (s *Service) server(ctx context.Context) (dbgen.Server, error) {
	row, err := s.q.GetServer(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return dbgen.Server{}, ErrNoServer
	}
	if err != nil {
		return dbgen.Server{}, fmt.Errorf("loading the media server: %w", err)
	}
	return row, nil
}

// GetServer returns the media server, with Configured false when there is
// none.
func (s *Service) GetServer(ctx context.Context) (Server, error) {
	row, err := s.server(ctx)
	if errors.Is(err, ErrNoServer) {
		return Server{}, nil
	}
	if err != nil {
		return Server{}, err
	}
	return Server{
		Configured:     true,
		Name:           row.Name,
		URL:            row.Url,
		LastReadAt:     parseStamp(row.LastReadAt),
		LastReadOK:     row.LastReadOk,
		LastError:      row.LastError,
		LastFullReadAt: parseStamp(row.LastFullReadAt),
	}, nil
}

// InvalidServerError says why a connection was not saved, in words for
// the person who entered it.
type InvalidServerError struct{ Reason string }

func (e InvalidServerError) Error() string { return e.Reason }

// SetServer saves the media server's address and token after checking
// that a Plex server answers there and accepts the token. An empty token
// keeps the one already stored.
func (s *Service) SetServer(ctx context.Context, rawURL, token string) (Server, error) {
	cleanURL, err := plex.CleanURL(rawURL)
	if err != nil {
		return Server{}, InvalidServerError{err.Error()}
	}
	token = strings.TrimSpace(token)

	existing, err := s.server(ctx)
	hasExisting := err == nil
	if err != nil && !errors.Is(err, ErrNoServer) {
		return Server{}, err
	}
	if token == "" {
		if !hasExisting {
			return Server{}, InvalidServerError{"a token is needed"}
		}
		token = existing.Token
	}

	info, err := s.plexClient(cleanURL, token).Identify(ctx)
	switch {
	case errors.Is(err, plex.ErrUnauthorized):
		return Server{}, InvalidServerError{"the server refused the token"}
	case err != nil:
		return Server{}, InvalidServerError{fmt.Sprintf("could not reach a Plex server at %s: %v", cleanURL, err)}
	}

	now := stamp(s.now())
	if hasExisting {
		_, err = s.q.UpdateServerConnection(ctx, dbgen.UpdateServerConnectionParams{
			Name: info.Name, Url: cleanURL, Token: token, UpdatedAt: now, ID: existing.ID,
		})
	} else {
		_, err = s.q.CreateServer(ctx, dbgen.CreateServerParams{
			ID: uuid.NewString(), Name: info.Name, Url: cleanURL, Token: token, CreatedAt: now, UpdatedAt: now,
		})
	}
	if err != nil {
		return Server{}, fmt.Errorf("saving the media server: %w", err)
	}
	return s.GetServer(ctx)
}

// Play is one completed playback, with who, what and on what.
type Play struct {
	ID         string
	WatchedAt  time.Time
	PersonID   string
	PersonName string
	TitleID    string
	Kind       string // "movie" or "episode"
	Title      string
	Year       int64
	ShowTitle  string
	Season     int64
	Episode    int64
	TMDBID     int64
	ShowTMDBID int64
	// Matched is false when the item was already gone from the media
	// server when the play was first seen.
	Matched        bool
	PlayerName     string
	PlayerPlatform string
	// ShowKey identifies the show for Show; episodes only.
	ShowKey string
	// Poster is the picture path for Image: the movie's poster, or the
	// show's for an episode. Empty when there is none.
	Poster string
}

// Filter narrows List. Zero values mean "any".
type Filter struct {
	PersonID string
	Kind     string
	Search   string
	Page     int // from 1
	PerPage  int
}

// List returns one page of plays, newest first, and how many match in all.
func (s *Service) List(ctx context.Context, f Filter) ([]Play, int64, error) {
	if f.PerPage <= 0 || f.PerPage > 200 {
		f.PerPage = 50
	}
	if f.Page < 1 {
		f.Page = 1
	}
	search := strings.TrimSpace(f.Search)

	total, err := s.q.CountPlays(ctx, dbgen.CountPlaysParams{PersonID: f.PersonID, Kind: f.Kind, Search: search})
	if err != nil {
		return nil, 0, fmt.Errorf("counting plays: %w", err)
	}
	rows, err := s.q.ListPlays(ctx, dbgen.ListPlaysParams{
		PersonID:  f.PersonID,
		Kind:      f.Kind,
		Search:    search,
		RowLimit:  int64(f.PerPage),
		RowOffset: int64((f.Page - 1) * f.PerPage),
	})
	if err != nil {
		return nil, 0, fmt.Errorf("listing plays: %w", err)
	}
	out := make([]Play, 0, len(rows))
	for _, r := range rows {
		out = append(out, Play{
			ID:             r.ID,
			WatchedAt:      parseStamp(r.WatchedAt),
			PersonID:       r.PersonID,
			PersonName:     r.PersonName,
			TitleID:        r.TitleID,
			Kind:           r.Kind,
			Title:          r.Title,
			Year:           r.Year,
			ShowTitle:      r.ShowTitle,
			Season:         r.Season,
			Episode:        r.Episode,
			TMDBID:         r.TmdbID,
			ShowTMDBID:     r.ShowTmdbID,
			Matched:        r.Matched,
			PlayerName:     r.PlayerName,
			PlayerPlatform: r.PlayerPlatform,
			ShowKey:        r.ShowRatingKey,
			Poster:         poster(r.Kind, r.Thumb, r.ShowThumb),
		})
	}
	return out, total, nil
}

// Person is someone on the media server and how much they have played.
type Person struct {
	ID            string
	Name          string
	Plays         int64
	LastWatchedAt time.Time // zero when they have played nothing
}

// People lists everyone seen in the history, by name.
func (s *Service) People(ctx context.Context) ([]Person, error) {
	rows, err := s.q.ListPeople(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing people: %w", err)
	}
	out := make([]Person, 0, len(rows))
	for _, r := range rows {
		last, _ := r.LastWatchedAt.(string)
		out = append(out, Person{ID: r.ID, Name: r.Name, Plays: r.Plays, LastWatchedAt: parseStamp(last)})
	}
	return out, nil
}

// Coverage says whether the record can be relied on, for anything that
// would act on "this was never played".
type Coverage struct {
	// Trusted is true when a media server is set up, its last read
	// worked, and that read is recent.
	Trusted bool
	// Reason says why not, in words; empty when Trusted.
	Reason string
	// Since is the oldest play on record. A title added to a library
	// before this may have plays the record does not hold.
	Since      time.Time
	LastReadAt time.Time
	Plays      int64
}

// Coverage reports how far the record can be trusted.
func (s *Service) Coverage(ctx context.Context) (Coverage, error) {
	srv, err := s.GetServer(ctx)
	if err != nil {
		return Coverage{}, err
	}
	totals, err := s.q.PlayTotals(ctx)
	if err != nil {
		return Coverage{}, fmt.Errorf("counting plays: %w", err)
	}
	first, _ := totals.FirstWatchedAt.(string)
	c := Coverage{Since: parseStamp(first), LastReadAt: srv.LastReadAt, Plays: totals.Plays}

	switch {
	case !srv.Configured:
		c.Reason = "no media server is set up"
	case srv.LastReadAt.IsZero():
		c.Reason = "the history has not been read yet"
	case !srv.LastReadOK:
		c.Reason = "the last read of the history failed: " + srv.LastError
	case s.now().Sub(srv.LastReadAt) > staleAfter:
		c.Reason = "the history has not been read since " + srv.LastReadAt.Format("2 Jan 2006")
	default:
		c.Trusted = true
	}
	return c, nil
}
