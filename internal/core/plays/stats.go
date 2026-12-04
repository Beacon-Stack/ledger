package plays

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	dbgen "github.com/beacon-stack/tracker/internal/db/generated"
)

// ErrNotFound is returned for a movie or show the record does not hold.
var ErrNotFound = errors.New("not on record")

// poster picks the picture that stands for a play: the show's poster for
// an episode, the item's own otherwise.
func poster(kind, thumb, showThumb string) string {
	if kind == "episode" {
		return showThumb
	}
	return thumb
}

// Amount is how much was watched: completed plays, and their running
// time. The history holds completed plays only and not how long each
// took, so Minutes is the sum of the titles' running times.
type Amount struct {
	Plays   int
	Minutes int
}

func (a *Amount) add(durationMs int64) {
	a.Plays++
	a.Minutes += int(durationMs / 60000)
}

// Split is an amount watched, divided into movies and episodes.
type Split struct {
	Movies   Amount
	Episodes Amount
}

// Plays is the movie and episode plays together.
func (s Split) Plays() int { return s.Movies.Plays + s.Episodes.Plays }

func (s *Split) add(isMovie bool, durationMs int64) {
	if isMovie {
		s.Movies.add(durationMs)
	} else {
		s.Episodes.add(durationMs)
	}
}

// Bucket is one day or week of the Over Time series.
type Bucket struct {
	Start string // the day, or the Monday of the week, as 2006-01-02
	Split
}

// TopTitle is a movie or show in a most-watched list.
type TopTitle struct {
	// Key is the movie's title id or the show's key, for Movie and Show.
	// Empty for a show that can no longer be opened.
	Key string
	// Kind is "movie" or "show".
	Kind     string
	Title    string
	Year     int64
	Poster   string
	Art      string
	Amount   Amount
	People   []string
	LastSeen time.Time
}

// TopPerson is one person's share of what was watched.
type TopPerson struct {
	ID       string
	Name     string
	Amount   Amount
	Movies   int
	Episodes int
	LastSeen time.Time
}

// TopPlayer is one player's share.
type TopPlayer struct {
	Name     string
	Platform string
	Amount   Amount
}

// Stats is the summary of the plays in a period.
type Stats struct {
	Total    Amount
	Movies   Amount
	Episodes Amount
	// Titles is how many different movies and shows were watched.
	Titles int
	// BucketUnit is "day" or "week".
	BucketUnit string
	Buckets    []Bucket
	// Weekdays runs Monday to Sunday; Hours from midnight.
	Weekdays  [7]Split
	Hours     [24]Split
	TopMovies []TopTitle
	TopShows  []TopTitle
	People    []TopPerson
	Players   []TopPlayer
	// Recent is the latest movies and shows watched, each once.
	Recent []TopTitle
	// From is the first day of the period: the day asked for, or the
	// day of the oldest play when all of the record was asked for.
	From time.Time
}

// StatsFilter chooses what Stats summarises.
type StatsFilter struct {
	PersonID string
	// Days is how many days back from today to cover; 0 is everything.
	Days int
	// Loc is the time zone days, weekdays and hours are counted in.
	Loc *time.Location
}

// topN is how long the most-watched lists are.
const topN = 6

// recentN is how many recently watched titles Stats returns.
const recentN = 14

func dayOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// mondayIndex is the weekday counted from Monday as 0.
func mondayIndex(t time.Time) int { return (int(t.Weekday()) + 6) % 7 }

type titleAgg struct {
	TopTitle
	people map[string]bool
}

func (a *titleAgg) seen(person string, durationMs int64, at time.Time) {
	a.Amount.add(durationMs)
	if !a.people[person] {
		a.people[person] = true
		a.People = append(a.People, person)
	}
	if at.After(a.LastSeen) {
		a.LastSeen = at
	}
}

func top(m map[string]*titleAgg, n int) []TopTitle {
	out := make([]TopTitle, 0, len(m))
	for _, a := range m {
		sort.Strings(a.People)
		out = append(out, a.TopTitle)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Amount.Plays != out[j].Amount.Plays {
			return out[i].Amount.Plays > out[j].Amount.Plays
		}
		if !out[i].LastSeen.Equal(out[j].LastSeen) {
			return out[i].LastSeen.After(out[j].LastSeen)
		}
		return out[i].Title < out[j].Title
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// showKey is what groups a show's episodes: the server's key for the
// show, or its title when the episode was gone before it could be looked
// up. The second return is the key Show accepts, empty in that case.
func showKey(ratingKey, title string) (group, open string) {
	if ratingKey != "" {
		return "show:" + ratingKey, ratingKey
	}
	return "title:" + title, ""
}

// period is the stretch of days a summary covers and how it is cut into
// columns. Stats and Slice share it so a column's plays are exactly the
// ones its bar counted.
type period struct {
	from  time.Time // first day
	today time.Time
	unit  string // "day" or "week"
}

// period works out the stretch for rows (newest first) and a number of
// days back, 0 meaning from the oldest play.
func (s *Service) period(rows []dbgen.ListPlaysDetailedRow, days int, loc *time.Location) period {
	pd := period{today: dayOf(s.now().In(loc)), unit: "day"}
	switch {
	case days > 0:
		pd.from = pd.today.AddDate(0, 0, -(days - 1))
	case len(rows) > 0:
		pd.from = dayOf(parseStamp(rows[len(rows)-1].WatchedAt).In(loc))
	default:
		pd.from = pd.today
	}
	if int(pd.today.Sub(pd.from).Hours()/24)+1 > 45 {
		pd.unit = "week"
	}
	return pd
}

func (pd period) step() int {
	if pd.unit == "week" {
		return 7
	}
	return 1
}

// bucketStart is the day a time's column starts on: the day itself, or
// the Monday of its week.
func (pd period) bucketStart(t time.Time) time.Time {
	d := dayOf(t)
	if pd.unit == "week" {
		d = d.AddDate(0, 0, -mondayIndex(d))
	}
	return d
}

// SliceFilter picks the plays behind one column of a chart: the same
// people, days and time zone as the StatsFilter that drew it, and one of
// Bucket, Weekday or Hour.
type SliceFilter struct {
	StatsFilter
	// Bucket is a column of the Over Time chart, by its Start.
	Bucket string
	// Weekday is a column of the weekday chart, 0 for Monday; nil for none.
	Weekday *int
	// Hour is a column of the hour chart; nil for none.
	Hour *int
}

// SlicePlay is one play behind a chart column.
type SlicePlay struct {
	ID         string
	WatchedAt  time.Time
	PersonID   string
	PersonName string
	Kind       string
	Title      string
	Year       int64
	ShowTitle  string
	Season     int64
	Episode    int64
	TitleID    string
	ShowKey    string
	Poster     string
	PlayerName string
}

// Slice lists the plays one chart column counted, newest first.
func (s *Service) Slice(ctx context.Context, f SliceFilter) ([]SlicePlay, error) {
	loc := f.Loc
	if loc == nil {
		loc = time.UTC
	}
	rows, err := s.q.ListPlaysDetailed(ctx, dbgen.ListPlaysDetailedParams{PersonID: f.PersonID})
	if err != nil {
		return nil, fmt.Errorf("loading plays: %w", err)
	}
	pd := s.period(rows, f.Days, loc)

	out := []SlicePlay{}
	for _, r := range rows {
		at := parseStamp(r.WatchedAt).In(loc)
		if at.Before(pd.from) {
			continue
		}
		switch {
		case f.Bucket != "":
			if pd.bucketStart(at).Format("2006-01-02") != f.Bucket {
				continue
			}
		case f.Weekday != nil:
			if mondayIndex(at) != *f.Weekday {
				continue
			}
		case f.Hour != nil:
			if at.Hour() != *f.Hour {
				continue
			}
		}
		out = append(out, SlicePlay{
			ID: r.ID, WatchedAt: at, PersonID: r.PersonID, PersonName: r.PersonName,
			Kind: r.Kind, Title: r.Title, Year: r.Year, ShowTitle: r.ShowTitle,
			Season: r.Season, Episode: r.Episode, TitleID: r.TitleID, ShowKey: r.ShowRatingKey,
			Poster: poster(r.Kind, r.Thumb, r.ShowThumb), PlayerName: r.PlayerName,
		})
	}
	return out, nil
}

// Stats summarises the plays the filter selects.
func (s *Service) Stats(ctx context.Context, f StatsFilter) (Stats, error) {
	loc := f.Loc
	if loc == nil {
		loc = time.UTC
	}
	rows, err := s.q.ListPlaysDetailed(ctx, dbgen.ListPlaysDetailedParams{PersonID: f.PersonID})
	if err != nil {
		return Stats{}, fmt.Errorf("loading plays: %w", err)
	}

	pd := s.period(rows, f.Days, loc)
	from := pd.from
	st := Stats{From: from, BucketUnit: pd.unit}
	bucketStart := pd.bucketStart
	index := map[string]int{}
	for d := bucketStart(from); !d.After(pd.today); d = d.AddDate(0, 0, pd.step()) {
		key := d.Format("2006-01-02")
		index[key] = len(st.Buckets)
		st.Buckets = append(st.Buckets, Bucket{Start: key})
	}

	movies := map[string]*titleAgg{}
	shows := map[string]*titleAgg{}
	people := map[string]*TopPerson{}
	players := map[string]*TopPlayer{}
	recentSeen := map[string]bool{}

	for _, r := range rows {
		at := parseStamp(r.WatchedAt).In(loc)
		if at.Before(from) {
			continue
		}
		isMovie := r.Kind == "movie"

		st.Total.add(r.DurationMs)
		if i, ok := index[bucketStart(at).Format("2006-01-02")]; ok {
			st.Buckets[i].add(isMovie, r.DurationMs)
		}
		st.Weekdays[mondayIndex(at)].add(isMovie, r.DurationMs)
		st.Hours[at.Hour()].add(isMovie, r.DurationMs)

		var group string
		var agg *titleAgg
		if isMovie {
			st.Movies.add(r.DurationMs)
			group = "movie:" + r.TitleID
			agg = movies[group]
			if agg == nil {
				agg = &titleAgg{TopTitle: TopTitle{Key: r.TitleID, Kind: "movie", Title: r.Title, Year: r.Year, Poster: r.Thumb, Art: r.Art}, people: map[string]bool{}}
				movies[group] = agg
			}
		} else {
			st.Episodes.add(r.DurationMs)
			var open string
			group, open = showKey(r.ShowRatingKey, r.ShowTitle)
			agg = shows[group]
			if agg == nil {
				agg = &titleAgg{TopTitle: TopTitle{Key: open, Kind: "show", Title: r.ShowTitle, Poster: r.ShowThumb, Art: r.Art}, people: map[string]bool{}}
				shows[group] = agg
			}
		}
		agg.seen(r.PersonName, r.DurationMs, at)

		// Rows are newest first, so the first sight of a title is its
		// latest play.
		if !recentSeen[group] && len(st.Recent) < recentN {
			recentSeen[group] = true
			st.Recent = append(st.Recent, TopTitle{
				Key: agg.Key, Kind: agg.Kind, Title: agg.Title, Year: agg.Year, Poster: agg.Poster, Art: agg.Art,
				People: []string{r.PersonName}, LastSeen: at,
			})
		}

		p := people[r.PersonID]
		if p == nil {
			p = &TopPerson{ID: r.PersonID, Name: r.PersonName}
			people[r.PersonID] = p
		}
		p.Amount.add(r.DurationMs)
		if isMovie {
			p.Movies++
		} else {
			p.Episodes++
		}
		if at.After(p.LastSeen) {
			p.LastSeen = at
		}

		if r.PlayerName != "" || r.PlayerPlatform != "" {
			key := r.PlayerName + "\x00" + r.PlayerPlatform
			pl := players[key]
			if pl == nil {
				pl = &TopPlayer{Name: r.PlayerName, Platform: r.PlayerPlatform}
				players[key] = pl
			}
			pl.Amount.add(r.DurationMs)
		}
	}

	st.Titles = len(movies) + len(shows)
	st.TopMovies = top(movies, topN)
	st.TopShows = top(shows, topN)
	for _, p := range people {
		st.People = append(st.People, *p)
	}
	sort.Slice(st.People, func(i, j int) bool {
		if st.People[i].Amount.Plays != st.People[j].Amount.Plays {
			return st.People[i].Amount.Plays > st.People[j].Amount.Plays
		}
		return st.People[i].Name < st.People[j].Name
	})
	for _, p := range players {
		st.Players = append(st.Players, *p)
	}
	sort.Slice(st.Players, func(i, j int) bool {
		if st.Players[i].Amount.Plays != st.Players[j].Amount.Plays {
			return st.Players[i].Amount.Plays > st.Players[j].Amount.Plays
		}
		return st.Players[i].Name < st.Players[j].Name
	})
	return st, nil
}

// Viewing is one play on a movie's or show's page.
type Viewing struct {
	WatchedAt  time.Time
	PersonID   string
	PersonName string
	PlayerName string
	// Season, Episode and EpisodeTitle are set for a show's viewings.
	Season       int64
	Episode      int64
	EpisodeTitle string
}

// EpisodeWatch is one episode of a show and who has played it.
type EpisodeWatch struct {
	Season   int64
	Episode  int64
	Title    string
	Plays    int
	People   []string
	LastSeen time.Time
}

// Detail is everything on record about one movie or show.
type Detail struct {
	Kind   string // "movie" or "show"
	Title  string
	Year   int64
	Poster string
	Art    string
	// TMDBID is the movie's or the show's.
	TMDBID   int64
	Amount   Amount
	People   []TopPerson
	Viewings []Viewing // newest first
	// Episodes is set for a show: every episode with a play, in order.
	Episodes []EpisodeWatch
}

func (d *Detail) fill(rows []dbgen.ListPlaysDetailedRow) {
	people := map[string]*TopPerson{}
	episodes := map[[2]int64]*EpisodeWatch{}
	for _, r := range rows {
		at := parseStamp(r.WatchedAt)
		d.Amount.add(r.DurationMs)
		v := Viewing{WatchedAt: at, PersonID: r.PersonID, PersonName: r.PersonName, PlayerName: r.PlayerName}
		if d.Kind == "show" {
			v.Season, v.Episode, v.EpisodeTitle = r.Season, r.Episode, r.Title
			key := [2]int64{r.Season, r.Episode}
			e := episodes[key]
			if e == nil {
				e = &EpisodeWatch{Season: r.Season, Episode: r.Episode, Title: r.Title}
				episodes[key] = e
			}
			e.Plays++
			seen := false
			for _, n := range e.People {
				seen = seen || n == r.PersonName
			}
			if !seen {
				e.People = append(e.People, r.PersonName)
			}
			if at.After(e.LastSeen) {
				e.LastSeen = at
			}
		}
		d.Viewings = append(d.Viewings, v)

		p := people[r.PersonID]
		if p == nil {
			p = &TopPerson{ID: r.PersonID, Name: r.PersonName}
			people[r.PersonID] = p
		}
		p.Amount.add(r.DurationMs)
		if at.After(p.LastSeen) {
			p.LastSeen = at
		}
	}
	for _, p := range people {
		d.People = append(d.People, *p)
	}
	sort.Slice(d.People, func(i, j int) bool {
		if d.People[i].Amount.Plays != d.People[j].Amount.Plays {
			return d.People[i].Amount.Plays > d.People[j].Amount.Plays
		}
		return d.People[i].Name < d.People[j].Name
	})
	for _, e := range episodes {
		sort.Strings(e.People)
		d.Episodes = append(d.Episodes, *e)
	}
	sort.Slice(d.Episodes, func(i, j int) bool {
		if d.Episodes[i].Season != d.Episodes[j].Season {
			return d.Episodes[i].Season < d.Episodes[j].Season
		}
		return d.Episodes[i].Episode < d.Episodes[j].Episode
	})
}

// Movie returns what is on record about the movie with the given title id.
func (s *Service) Movie(ctx context.Context, titleID string) (Detail, error) {
	t, err := s.q.GetTitle(ctx, titleID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && t.Kind != "movie") {
		return Detail{}, ErrNotFound
	}
	if err != nil {
		return Detail{}, fmt.Errorf("loading the movie: %w", err)
	}
	rows, err := s.q.ListPlaysDetailed(ctx, dbgen.ListPlaysDetailedParams{TitleID: titleID})
	if err != nil {
		return Detail{}, fmt.Errorf("loading plays: %w", err)
	}
	d := Detail{Kind: "movie", Title: t.Title, Year: t.Year, Poster: t.Thumb, Art: t.Art, TMDBID: t.TmdbID}
	d.fill(rows)
	return d, nil
}

// Show returns what is on record about the show with the given key (the
// ShowKey of one of its plays).
func (s *Service) Show(ctx context.Context, key string) (Detail, error) {
	if key == "" {
		return Detail{}, ErrNotFound
	}
	t, err := s.q.GetShowTitle(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return Detail{}, ErrNotFound
	}
	if err != nil {
		return Detail{}, fmt.Errorf("loading the show: %w", err)
	}
	rows, err := s.q.ListPlaysDetailed(ctx, dbgen.ListPlaysDetailedParams{ShowRatingKey: key})
	if err != nil {
		return Detail{}, fmt.Errorf("loading plays: %w", err)
	}
	d := Detail{Kind: "show", Title: t.ShowTitle, Poster: t.ShowThumb, Art: t.Art, TMDBID: t.ShowTmdbID}
	d.fill(rows)
	return d, nil
}
