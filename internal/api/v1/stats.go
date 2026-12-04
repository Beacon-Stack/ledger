package v1

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/beacon-stack/tracker/internal/core/plays"
)

type amountBody struct {
	Plays   int `json:"plays" doc:"Completed plays"`
	Minutes int `json:"minutes" doc:"Their running time added up. The history does not say how long a play took."`
}

func toAmount(a plays.Amount) amountBody { return amountBody{Plays: a.Plays, Minutes: a.Minutes} }

type splitBody struct {
	Movies   amountBody `json:"movies"`
	Episodes amountBody `json:"episodes"`
}

func toSplit(s plays.Split) splitBody {
	return splitBody{Movies: toAmount(s.Movies), Episodes: toAmount(s.Episodes)}
}

type bucketBody struct {
	Start string `json:"start" doc:"The day, or the Monday of the week, as YYYY-MM-DD"`
	splitBody
}

type topTitleBody struct {
	Key      string     `json:"key,omitempty" doc:"A movie's id for /movies/{id}, or a show's key for /shows/{key}. Absent when it cannot be opened."`
	Kind     string     `json:"kind" enum:"movie,show"`
	Title    string     `json:"title"`
	Year     int64      `json:"year,omitempty"`
	Poster   string     `json:"poster,omitempty" doc:"Path for /image"`
	Art      string     `json:"art,omitempty" doc:"Path for /image"`
	Amount   amountBody `json:"amount"`
	People   []string   `json:"people"`
	LastSeen string     `json:"last_seen,omitempty" doc:"RFC3339 UTC"`
}

func toTopTitles(in []plays.TopTitle) []topTitleBody {
	out := make([]topTitleBody, 0, len(in))
	for _, t := range in {
		people := t.People
		if people == nil {
			people = []string{}
		}
		out = append(out, topTitleBody{
			Key: t.Key, Kind: t.Kind, Title: t.Title, Year: t.Year, Poster: t.Poster, Art: t.Art,
			Amount: toAmount(t.Amount), People: people, LastSeen: rfc3339(t.LastSeen),
		})
	}
	return out
}

type topPersonBody struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Amount   amountBody `json:"amount"`
	Movies   int        `json:"movies"`
	Episodes int        `json:"episodes"`
	LastSeen string     `json:"last_seen,omitempty" doc:"RFC3339 UTC"`
}

func toTopPeople(in []plays.TopPerson) []topPersonBody {
	out := make([]topPersonBody, 0, len(in))
	for _, p := range in {
		out = append(out, topPersonBody{
			ID: p.ID, Name: p.Name, Amount: toAmount(p.Amount),
			Movies: p.Movies, Episodes: p.Episodes, LastSeen: rfc3339(p.LastSeen),
		})
	}
	return out
}

type topPlayerBody struct {
	Name     string     `json:"name"`
	Platform string     `json:"platform,omitempty"`
	Amount   amountBody `json:"amount"`
}

type statsInput struct {
	PersonID string `query:"person_id" doc:"Only this person's plays"`
	Days     int    `query:"days" default:"0" minimum:"0" maximum:"3660" doc:"How many days back from today; 0 is everything"`
	TZ       string `query:"tz" doc:"Time zone to count days, weekdays and hours in, such as America/New_York. UTC when absent or unknown." maxLength:"64"`
}

type statsOutput struct {
	Body struct {
		From       string          `json:"from" doc:"First day of the period, YYYY-MM-DD"`
		Total      amountBody      `json:"total"`
		Movies     amountBody      `json:"movies"`
		Episodes   amountBody      `json:"episodes"`
		Titles     int             `json:"titles" doc:"Different movies and shows watched"`
		BucketUnit string          `json:"bucket_unit" enum:"day,week"`
		Buckets    []bucketBody    `json:"buckets"`
		Weekdays   []splitBody     `json:"weekdays" doc:"Monday to Sunday"`
		Hours      []splitBody     `json:"hours" doc:"Hour of the day, from midnight"`
		TopMovies  []topTitleBody  `json:"top_movies"`
		TopShows   []topTitleBody  `json:"top_shows"`
		People     []topPersonBody `json:"people"`
		Players    []topPlayerBody `json:"players"`
		Recent     []topTitleBody  `json:"recent" doc:"The latest movies and shows watched, each once"`
	}
}

// The first three fields repeat statsInput: huma does not read query
// parameters from an embedded struct.
type slicePlaysInput struct {
	PersonID string `query:"person_id" doc:"Only this person's plays"`
	Days     int    `query:"days" default:"0" minimum:"0" maximum:"3660" doc:"How many days back from today; 0 is everything"`
	TZ       string `query:"tz" doc:"Time zone, as for /stats" maxLength:"64"`
	Bucket   string `query:"bucket" doc:"A column of the over-time chart: its start, YYYY-MM-DD" maxLength:"10"`
	Weekday  int    `query:"weekday" default:"-1" minimum:"-1" maximum:"6" doc:"A column of the weekday chart, 0 for Monday; -1 for none"`
	Hour     int    `query:"hour" default:"-1" minimum:"-1" maximum:"23" doc:"A column of the hour chart; -1 for none"`
}

type slicePlayBody struct {
	ID         string `json:"id"`
	WatchedAt  string `json:"watched_at" doc:"RFC3339 UTC"`
	PersonID   string `json:"person_id"`
	PersonName string `json:"person_name"`
	Kind       string `json:"kind" enum:"movie,episode"`
	Title      string `json:"title"`
	Year       int64  `json:"year,omitempty"`
	ShowTitle  string `json:"show_title,omitempty"`
	Season     int64  `json:"season,omitempty"`
	Episode    int64  `json:"episode,omitempty"`
	TitleID    string `json:"title_id"`
	ShowKey    string `json:"show_key,omitempty"`
	Poster     string `json:"poster,omitempty" doc:"Path for /image"`
	PlayerName string `json:"player_name,omitempty"`
}

type slicePlaysOutput struct {
	Body struct {
		Plays []slicePlayBody `json:"plays" doc:"Newest first"`
	}
}

func location(tz string) *time.Location {
	if tz != "" {
		if l, err := time.LoadLocation(tz); err == nil {
			return l
		}
	}
	return time.UTC
}

type playingBody struct {
	Key         string `json:"key"`
	Kind        string `json:"kind" enum:"movie,episode"`
	Title       string `json:"title"`
	Year        int    `json:"year,omitempty"`
	ShowTitle   string `json:"show_title,omitempty"`
	Season      int    `json:"season,omitempty"`
	Episode     int    `json:"episode,omitempty"`
	PersonName  string `json:"person_name"`
	PlayerName  string `json:"player_name,omitempty"`
	Platform    string `json:"platform,omitempty"`
	State       string `json:"state" doc:"playing, paused or buffering"`
	PositionMs  int64  `json:"position_ms"`
	DurationMs  int64  `json:"duration_ms"`
	Transcoding bool   `json:"transcoding" doc:"The server is converting the video for the player"`
	Resolution  string `json:"resolution,omitempty"`
	Poster      string `json:"poster,omitempty" doc:"Path for /image"`
	Art         string `json:"art,omitempty" doc:"Path for /image"`
}

type nowOutput struct {
	Body struct {
		Playing []playingBody `json:"playing"`
		Error   string        `json:"error,omitempty" doc:"Set when the media server could not be asked"`
	}
}

type viewingBody struct {
	WatchedAt    string `json:"watched_at"`
	PersonID     string `json:"person_id"`
	PersonName   string `json:"person_name"`
	PlayerName   string `json:"player_name,omitempty"`
	Season       int64  `json:"season,omitempty"`
	Episode      int64  `json:"episode,omitempty"`
	EpisodeTitle string `json:"episode_title,omitempty"`
}

type episodeBody struct {
	Season   int64    `json:"season"`
	Episode  int64    `json:"episode"`
	Title    string   `json:"title"`
	Plays    int      `json:"plays"`
	People   []string `json:"people"`
	LastSeen string   `json:"last_seen,omitempty"`
}

type detailBody struct {
	Kind     string          `json:"kind" enum:"movie,show"`
	Title    string          `json:"title"`
	Year     int64           `json:"year,omitempty"`
	Poster   string          `json:"poster,omitempty" doc:"Path for /image"`
	Art      string          `json:"art,omitempty" doc:"Path for /image"`
	TMDBID   int64           `json:"tmdb_id,omitempty"`
	Amount   amountBody      `json:"amount"`
	People   []topPersonBody `json:"people"`
	Viewings []viewingBody   `json:"viewings" doc:"Newest first"`
	Episodes []episodeBody   `json:"episodes" doc:"A show's episodes that have a play, in order"`
}

type detailOutput struct {
	Body *detailBody
}

func toDetail(d plays.Detail) *detailBody {
	out := &detailBody{
		Kind: d.Kind, Title: d.Title, Year: d.Year, Poster: d.Poster, Art: d.Art, TMDBID: d.TMDBID,
		Amount: toAmount(d.Amount), People: toTopPeople(d.People),
		Viewings: make([]viewingBody, 0, len(d.Viewings)),
		Episodes: make([]episodeBody, 0, len(d.Episodes)),
	}
	for _, v := range d.Viewings {
		out.Viewings = append(out.Viewings, viewingBody{
			WatchedAt: rfc3339(v.WatchedAt), PersonID: v.PersonID, PersonName: v.PersonName,
			PlayerName: v.PlayerName, Season: v.Season, Episode: v.Episode, EpisodeTitle: v.EpisodeTitle,
		})
	}
	for _, e := range d.Episodes {
		out.Episodes = append(out.Episodes, episodeBody{
			Season: e.Season, Episode: e.Episode, Title: e.Title, Plays: e.Plays,
			People: e.People, LastSeen: rfc3339(e.LastSeen),
		})
	}
	return out
}

// RegisterStatsRoutes registers the summary, now-playing and detail
// endpoints.
func RegisterStatsRoutes(api huma.API, deps PlayDeps) {
	huma.Register(api, huma.Operation{
		OperationID: "get-stats",
		Method:      http.MethodGet,
		Path:        "/api/v1/stats",
		Summary:     "Summarise what was watched in a period",
		Tags:        []string{"Plays"},
	}, func(ctx context.Context, in *statsInput) (*statsOutput, error) {
		st, err := deps.Plays.Stats(ctx, plays.StatsFilter{PersonID: in.PersonID, Days: in.Days, Loc: location(in.TZ)})
		if err != nil {
			return nil, huma.NewError(http.StatusInternalServerError, "could not summarise the plays", err)
		}
		out := &statsOutput{}
		b := &out.Body
		b.From = st.From.Format("2006-01-02")
		b.Total, b.Movies, b.Episodes = toAmount(st.Total), toAmount(st.Movies), toAmount(st.Episodes)
		b.Titles = st.Titles
		b.BucketUnit = st.BucketUnit
		b.Buckets = make([]bucketBody, 0, len(st.Buckets))
		for _, k := range st.Buckets {
			b.Buckets = append(b.Buckets, bucketBody{Start: k.Start, splitBody: toSplit(k.Split)})
		}
		b.Weekdays = make([]splitBody, 0, 7)
		for _, a := range st.Weekdays {
			b.Weekdays = append(b.Weekdays, toSplit(a))
		}
		b.Hours = make([]splitBody, 0, 24)
		for _, a := range st.Hours {
			b.Hours = append(b.Hours, toSplit(a))
		}
		b.TopMovies, b.TopShows, b.Recent = toTopTitles(st.TopMovies), toTopTitles(st.TopShows), toTopTitles(st.Recent)
		b.People = toTopPeople(st.People)
		b.Players = make([]topPlayerBody, 0, len(st.Players))
		for _, p := range st.Players {
			b.Players = append(b.Players, topPlayerBody{Name: p.Name, Platform: p.Platform, Amount: toAmount(p.Amount)})
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-stats-plays",
		Method:      http.MethodGet,
		Path:        "/api/v1/stats/plays",
		Summary:     "The plays behind one column of a chart",
		Description: "Takes the same person, days and time zone as /stats, and one of bucket, weekday or hour.",
		Tags:        []string{"Plays"},
	}, func(ctx context.Context, in *slicePlaysInput) (*slicePlaysOutput, error) {
		f := plays.SliceFilter{
			StatsFilter: plays.StatsFilter{PersonID: in.PersonID, Days: in.Days, Loc: location(in.TZ)},
			Bucket:      in.Bucket,
		}
		if in.Weekday >= 0 {
			f.Weekday = &in.Weekday
		}
		if in.Hour >= 0 {
			f.Hour = &in.Hour
		}
		if f.Bucket == "" && f.Weekday == nil && f.Hour == nil {
			return nil, huma.NewError(http.StatusUnprocessableEntity, "Give one of bucket, weekday or hour.")
		}
		rows, err := deps.Plays.Slice(ctx, f)
		if err != nil {
			return nil, huma.NewError(http.StatusInternalServerError, "could not list the plays", err)
		}
		out := &slicePlaysOutput{}
		out.Body.Plays = make([]slicePlayBody, 0, len(rows))
		for _, p := range rows {
			out.Body.Plays = append(out.Body.Plays, slicePlayBody{
				ID: p.ID, WatchedAt: rfc3339(p.WatchedAt), PersonID: p.PersonID, PersonName: p.PersonName,
				Kind: p.Kind, Title: p.Title, Year: p.Year, ShowTitle: p.ShowTitle, Season: p.Season, Episode: p.Episode,
				TitleID: p.TitleID, ShowKey: p.ShowKey, Poster: p.Poster, PlayerName: p.PlayerName,
			})
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-now",
		Method:      http.MethodGet,
		Path:        "/api/v1/now",
		Summary:     "What is playing right now",
		Description: "Asks the media server. When it cannot be asked the list is empty and error says why.",
		Tags:        []string{"Plays"},
	}, func(ctx context.Context, _ *struct{}) (*nowOutput, error) {
		out := &nowOutput{}
		out.Body.Playing = []playingBody{}
		playing, err := deps.Plays.Now(ctx)
		if err != nil {
			// Not an error of this request: the page shows the rest
			// and says the media server could not be asked.
			out.Body.Error = err.Error()
			return out, nil //nolint:nilerr
		}
		for _, p := range playing {
			out.Body.Playing = append(out.Body.Playing, playingBody{
				Key: p.Key, Kind: p.Kind, Title: p.Title, Year: p.Year,
				ShowTitle: p.ShowTitle, Season: p.Season, Episode: p.Episode,
				PersonName: p.PersonName, PlayerName: p.PlayerName, Platform: p.Platform,
				State: p.State, PositionMs: p.Position.Milliseconds(), DurationMs: p.Duration.Milliseconds(),
				Transcoding: p.Transcoding, Resolution: p.Resolution, Poster: p.Poster, Art: p.Art,
			})
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-movie",
		Method:      http.MethodGet,
		Path:        "/api/v1/movies/{id}",
		Summary:     "Everything on record about one movie",
		Tags:        []string{"Plays"},
	}, func(ctx context.Context, in *struct {
		ID string `path:"id" maxLength:"64"`
	}) (*detailOutput, error) {
		d, err := deps.Plays.Movie(ctx, in.ID)
		if errors.Is(err, plays.ErrNotFound) {
			return nil, huma.NewError(http.StatusNotFound, "That movie is not on record.")
		}
		if err != nil {
			return nil, huma.NewError(http.StatusInternalServerError, "could not load the movie", err)
		}
		return &detailOutput{Body: toDetail(d)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-show",
		Method:      http.MethodGet,
		Path:        "/api/v1/shows/{key}",
		Summary:     "Everything on record about one show",
		Tags:        []string{"Plays"},
	}, func(ctx context.Context, in *struct {
		Key string `path:"key" maxLength:"64"`
	}) (*detailOutput, error) {
		d, err := deps.Plays.Show(ctx, in.Key)
		if errors.Is(err, plays.ErrNotFound) {
			return nil, huma.NewError(http.StatusNotFound, "That show is not on record.")
		}
		if err != nil {
			return nil, huma.NewError(http.StatusInternalServerError, "could not load the show", err)
		}
		return &detailOutput{Body: toDetail(d)}, nil
	})
}

// ImageHandler serves the media server's pictures, fetched with the
// stored token so the browser never needs it:
//
//	GET /api/v1/image?path=/library/metadata/12/thumb/34&size=poster
//
// Only poster and background paths of library items are accepted, so the
// endpoint cannot be used to fetch anything else from the media server.
func ImageHandler(deps PlayDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		data, ctype, err := deps.Plays.Image(r.Context(), q.Get("path"), plays.ImageSize(q.Get("size")))
		switch {
		case errors.Is(err, plays.ErrBadImage):
			http.Error(w, "not a picture path", http.StatusBadRequest)
			return
		case errors.Is(err, plays.ErrNotFound), errors.Is(err, plays.ErrNoServer):
			http.Error(w, "no such picture", http.StatusNotFound)
			return
		case err != nil:
			http.Error(w, "the media server did not give the picture", http.StatusBadGateway)
			return
		}
		// A path carries the picture's version, so what it names never
		// changes.
		w.Header().Set("Cache-Control", "private, max-age=2592000, immutable")
		w.Header().Set("Content-Type", ctype)
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// Bytes the media server labelled as an image, served as one and
		// never as a page.
		_, _ = w.Write(data) //nolint:gosec
	}
}
