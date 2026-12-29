package plays

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/beacon-stack/ledger/internal/core/plex"
	dbgen "github.com/beacon-stack/ledger/internal/db/generated"
	"github.com/beacon-stack/ledger/internal/events"
)

// ReadResult says what one read of the history found.
type ReadResult struct {
	Full  bool // the whole history was read, not only the recent part
	Seen  int  // movie and episode plays in what the server sent
	Added int  // of those, new to the record
}

// Read brings the record up to date with the media server's history. With
// full set it reads all of the history; otherwise only what is new since
// the last read (and all of it the first time). Either way a play already
// on record is left alone.
//
// The outcome is stored on the server row, so a failed read shows in
// Coverage.
func (s *Service) Read(ctx context.Context, full bool) (ReadResult, error) {
	s.readMu.Lock()
	defer s.readMu.Unlock()

	srv, err := s.server(ctx)
	if err != nil {
		return ReadResult{}, err
	}

	last := parseStamp(srv.LastReadAt)
	if last.IsZero() || !srv.LastReadOk {
		full = true
	}
	var since time.Time
	if !full {
		since = last.Add(-readOverlap)
	}

	started := s.now()
	finished := s.metrics.readStarted(full)
	res, err := s.read(ctx, srv, since)
	res.Full = full
	finished(ctx, res, err)

	errText := ""
	if err != nil {
		errText = err.Error()
	}
	// Recorded even when ctx was cancelled mid-read, so a shutdown does
	// not leave the last outcome unknown.
	recCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if recErr := s.q.RecordServerRead(recCtx, dbgen.RecordServerReadParams{
		LastReadAt: stamp(started), LastReadOk: err == nil, LastError: errText, ID: srv.ID,
	}); recErr != nil {
		s.logger.Warn("could not record the outcome of the history read", "error", recErr)
	}
	if err != nil {
		return res, err
	}
	if full {
		if recErr := s.q.RecordServerFullRead(recCtx, dbgen.RecordServerFullReadParams{
			LastFullReadAt: stamp(started), ID: srv.ID,
		}); recErr != nil {
			s.logger.Warn("could not record the full history read", "error", recErr)
		}
	}

	s.logger.Info("history read", "full", full, "seen", res.Seen, "added", res.Added)
	if res.Added > 0 && s.bus != nil {
		s.bus.Publish(ctx, events.Event{Type: events.TypePlaysAdded, Data: map[string]any{"added": res.Added}})
	}
	return res, nil
}

func (s *Service) read(ctx context.Context, srv dbgen.Server, since time.Time) (ReadResult, error) {
	var res ReadResult
	client := s.plexClient(srv.Url, srv.Token)

	history, err := client.History(ctx, since)
	if err != nil {
		return res, err
	}

	known := map[string]bool{}
	keys, err := s.q.ListHistoryKeys(ctx, srv.ID)
	if err != nil {
		return res, fmt.Errorf("loading the plays on record: %w", err)
	}
	for _, k := range keys {
		known[k] = true
	}

	var fresh []plex.Play
	for _, p := range history {
		if p.Kind != "movie" && p.Kind != "episode" {
			continue
		}
		res.Seen++
		if p.HistoryKey == "" || known[p.HistoryKey] {
			continue
		}
		known[p.HistoryKey] = true
		fresh = append(fresh, p)
	}
	if since.IsZero() {
		s.fillArtwork(ctx, client, srv.ID)
	}
	if len(fresh) == 0 {
		return res, nil
	}

	// The history names people and players by number only.
	accounts, err := client.Accounts(ctx)
	if err != nil {
		return res, err
	}
	accountNames := map[int64]string{}
	for _, a := range accounts {
		accountNames[a.ID] = a.Name
	}
	devices, err := client.Devices(ctx)
	if err != nil {
		return res, err
	}
	deviceByID := map[int64]plex.Device{}
	for _, d := range devices {
		deviceByID[d.ID] = d
	}

	r := &reader{s: s, client: client, serverID: srv.ID, now: stamp(s.now()),
		people: map[int64]string{}, players: map[int64]string{}, titles: map[string]string{}, shows: map[string]int64{}}

	// Oldest first, so a read that is interrupted leaves no gap behind
	// the plays it did store.
	for i := len(fresh) - 1; i >= 0; i-- {
		p := fresh[i]

		titleID, err := r.title(ctx, p)
		if err != nil {
			return res, err
		}
		name := accountNames[p.AccountID]
		if name == "" {
			name = "Account " + strconv.FormatInt(p.AccountID, 10)
		}
		personID, err := r.person(ctx, p.AccountID, name)
		if err != nil {
			return res, err
		}
		playerID, err := r.player(ctx, p.DeviceID, deviceByID[p.DeviceID])
		if err != nil {
			return res, err
		}

		if err := s.q.CreatePlay(ctx, dbgen.CreatePlayParams{
			ID:         uuid.NewString(),
			ServerID:   srv.ID,
			HistoryKey: p.HistoryKey,
			PersonID:   personID,
			TitleID:    titleID,
			PlayerID:   playerID,
			WatchedAt:  stamp(p.WatchedAt),
			CreatedAt:  r.now,
		}); err != nil {
			return res, fmt.Errorf("storing a play of %q: %w", p.Title, err)
		}
		res.Added++
	}
	return res, nil
}

// reader holds what one read has already looked up, so each person,
// player, title and show costs one query or request however many plays
// name it.
type reader struct {
	s        *Service
	client   *plex.Client
	serverID string
	now      string

	people  map[int64]string  // account id -> people.id
	players map[int64]string  // device id -> players.id
	titles  map[string]string // rating key -> titles.id
	shows   map[string]int64  // show rating key -> TMDB id (0: none)
}

func (r *reader) person(ctx context.Context, accountID int64, name string) (string, error) {
	if id, ok := r.people[accountID]; ok {
		return id, nil
	}
	id, err := r.s.q.UpsertPerson(ctx, dbgen.UpsertPersonParams{
		ID: uuid.NewString(), ServerID: r.serverID, AccountID: accountID, Name: name, CreatedAt: r.now,
	})
	if err != nil {
		return "", fmt.Errorf("storing %q: %w", name, err)
	}
	r.people[accountID] = id
	return id, nil
}

// player returns the players.id for a device, or nil when the history
// names none.
func (r *reader) player(ctx context.Context, deviceID int64, d plex.Device) (*string, error) {
	if deviceID == 0 {
		return nil, nil
	}
	if id, ok := r.players[deviceID]; ok {
		return &id, nil
	}
	id, err := r.s.q.UpsertPlayer(ctx, dbgen.UpsertPlayerParams{
		ID: uuid.NewString(), ServerID: r.serverID, DeviceID: deviceID, Name: d.Name, Platform: d.Platform, CreatedAt: r.now,
	})
	if err != nil {
		return nil, fmt.Errorf("storing player %d: %w", deviceID, err)
	}
	r.players[deviceID] = id
	return &id, nil
}

// title returns the titles.id for the item a play names, looking the item
// up on the media server the first time it is seen.
func (r *reader) title(ctx context.Context, p plex.Play) (string, error) {
	// An entry whose item the server has forgotten entirely still gets a
	// title of its own, keyed by the history entry.
	key := p.RatingKey
	if key == "" {
		key = "history:" + p.HistoryKey
	}
	if id, ok := r.titles[key]; ok {
		return id, nil
	}
	row, err := r.s.q.GetTitleByRatingKey(ctx, dbgen.GetTitleByRatingKeyParams{ServerID: r.serverID, RatingKey: key})
	if err == nil {
		r.titles[key] = row.ID
		return row.ID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("loading title %s: %w", key, err)
	}

	// What the history itself says; all there is when the item is gone.
	params := dbgen.CreateTitleParams{
		ID:        uuid.NewString(),
		ServerID:  r.serverID,
		RatingKey: key,
		Kind:      p.Kind,
		Title:     p.Title,
		ShowTitle: p.ShowTitle,
		Season:    int64(p.Season),
		Episode:   int64(p.Episode),
		Matched:   false,
		CreatedAt: r.now,
	}

	if p.RatingKey != "" {
		item, err := r.client.Item(ctx, p.RatingKey)
		switch {
		case errors.Is(err, plex.ErrNotFound):
			// Deleted from the server since it was played.
		case err != nil:
			// Anything else may pass; fail the read so the play is
			// tried again with its details rather than stored without.
			return "", err
		default:
			params.Matched = true
			params.Title = item.Title
			params.Year = int64(item.Year)
			params.TmdbID = item.TMDBID
			params.TvdbID = item.TVDBID
			params.ImdbID = item.IMDBID
			params.DurationMs = item.Duration.Milliseconds()
			params.Thumb = item.Thumb
			params.ShowThumb = item.ShowThumb
			params.Art = item.Art
			params.ArtworkAt = r.now
			if p.Kind == "episode" {
				params.ShowTitle = item.ShowTitle
				params.ShowRatingKey = item.ShowRatingKey
				params.Season = int64(item.Season)
				params.Episode = int64(item.Episode)
				params.ShowTmdbID, err = r.show(ctx, item.ShowRatingKey)
				if err != nil {
					return "", err
				}
			}
		}
	}

	created, err := r.s.q.CreateTitle(ctx, params)
	if err != nil {
		return "", fmt.Errorf("storing title %q: %w", params.Title, err)
	}
	r.titles[key] = created.ID
	return created.ID, nil
}

// show returns a show's TMDB id, 0 when it has none or is gone.
func (r *reader) show(ctx context.Context, ratingKey string) (int64, error) {
	if ratingKey == "" {
		return 0, nil
	}
	if id, ok := r.shows[ratingKey]; ok {
		return id, nil
	}
	id, err := r.s.q.ShowTMDBID(ctx, dbgen.ShowTMDBIDParams{ServerID: r.serverID, ShowRatingKey: ratingKey})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("loading show %s: %w", ratingKey, err)
	}
	if err != nil {
		item, itemErr := r.client.Item(ctx, ratingKey)
		if itemErr != nil && !errors.Is(itemErr, plex.ErrNotFound) {
			return 0, itemErr
		}
		id = item.TMDBID
	}
	r.shows[ratingKey] = id
	return id, nil
}

// fillArtwork looks up the pictures of titles stored before pictures were
// recorded. It is best effort: a title it cannot look up now is tried
// again on the next full read.
func (s *Service) fillArtwork(ctx context.Context, client *plex.Client, serverID string) {
	rows, err := s.q.ListTitlesWithoutArtwork(ctx, serverID)
	if err != nil {
		s.logger.Warn("could not list titles without pictures", "error", err)
		return
	}
	now := stamp(s.now())
	for _, t := range rows {
		item, err := client.Item(ctx, t.RatingKey)
		if err != nil && !errors.Is(err, plex.ErrNotFound) {
			s.logger.Warn("could not look up a title's pictures", "title", t.Title, "error", err)
			return
		}
		// A title gone from the server is marked as looked up, with no
		// pictures, so it is not asked for again.
		if err := s.q.SetTitleArtwork(ctx, dbgen.SetTitleArtworkParams{
			Thumb: item.Thumb, ShowThumb: item.ShowThumb, Art: item.Art, ArtworkAt: now, ID: t.ID,
		}); err != nil {
			s.logger.Warn("could not store a title's pictures", "title", t.Title, "error", err)
			return
		}
	}
}
