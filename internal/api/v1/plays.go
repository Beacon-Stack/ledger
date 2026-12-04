package v1

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/beacon-stack/tracker/internal/core/plays"
)

// PlayDeps is what the play and media server endpoints need.
type PlayDeps struct {
	Plays *plays.Service
	// Collector runs reads in the background. Nil (tests) reads nothing
	// on request.
	Collector *plays.Collector
}

type serverBody struct {
	Configured     bool   `json:"configured" doc:"Whether a media server is set up"`
	Kind           string `json:"kind" doc:"Kind of media server; only plex today"`
	Name           string `json:"name" doc:"The server's own name"`
	URL            string `json:"url" doc:"The server's address"`
	TokenSet       bool   `json:"token_set" doc:"Whether a token is stored. The token itself is never returned."`
	LastReadAt     string `json:"last_read_at,omitempty" doc:"When the history was last read, RFC3339 UTC"`
	LastReadOK     bool   `json:"last_read_ok" doc:"Whether that read worked"`
	LastError      string `json:"last_error,omitempty" doc:"What went wrong, when it did not"`
	LastFullReadAt string `json:"last_full_read_at,omitempty" doc:"When all of the history was last read, RFC3339 UTC"`
}

type serverOutput struct {
	Body *serverBody
}

type updateServerInput struct {
	Body struct {
		URL   string `json:"url" doc:"The server's address, such as http://192.168.1.10:32400" minLength:"1" maxLength:"500"`
		Token string `json:"token,omitempty" doc:"The server's token. Leave empty to keep the stored one." maxLength:"200"`
	}
}

type readOutput struct {
	Body struct {
		Message string `json:"message"`
	}
}

type playBody struct {
	ID             string `json:"id"`
	WatchedAt      string `json:"watched_at" doc:"When the play finished, RFC3339 UTC"`
	PersonID       string `json:"person_id"`
	PersonName     string `json:"person_name"`
	Kind           string `json:"kind" enum:"movie,episode"`
	Title          string `json:"title" doc:"The movie's or the episode's title"`
	Year           int64  `json:"year,omitempty"`
	ShowTitle      string `json:"show_title,omitempty" doc:"Episodes only"`
	Season         int64  `json:"season,omitempty" doc:"Episodes only"`
	Episode        int64  `json:"episode,omitempty" doc:"Episodes only"`
	TMDBID         int64  `json:"tmdb_id,omitempty" doc:"The movie's or the episode's TMDB id"`
	ShowTMDBID     int64  `json:"show_tmdb_id,omitempty" doc:"The show's TMDB id; episodes only"`
	Matched        bool   `json:"matched" doc:"False when the item was already gone from the media server when the play was first seen"`
	PlayerName     string `json:"player_name,omitempty"`
	PlayerPlatform string `json:"player_platform,omitempty"`
	TitleID        string `json:"title_id" doc:"For /movies/{id} when the play is of a movie"`
	ShowKey        string `json:"show_key,omitempty" doc:"For /shows/{key}; episodes only"`
	Poster         string `json:"poster,omitempty" doc:"Path for /image: the movie's poster, or the show's"`
}

type listPlaysInput struct {
	PersonID string `query:"person_id" doc:"Only this person's plays"`
	Kind     string `query:"kind" enum:"movie,episode," doc:"Only movies or only episodes"`
	Search   string `query:"q" doc:"Only titles or shows containing this text" maxLength:"200"`
	Page     int    `query:"page" default:"1" minimum:"1"`
	PerPage  int    `query:"per_page" default:"50" minimum:"1" maximum:"200"`
}

type listPlaysOutput struct {
	Body struct {
		Plays   []playBody `json:"plays"`
		Total   int64      `json:"total" doc:"Plays matching the filter, across all pages"`
		Page    int        `json:"page"`
		PerPage int        `json:"per_page"`
	}
}

type personBody struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Plays         int64  `json:"plays"`
	LastWatchedAt string `json:"last_watched_at,omitempty" doc:"RFC3339 UTC; absent when they have played nothing"`
}

type listPeopleOutput struct {
	Body struct {
		People []personBody `json:"people"`
	}
}

type coverageOutput struct {
	Body struct {
		Trusted    bool   `json:"trusted" doc:"Whether the record is complete enough to act on. When false, do not treat a title without plays as unwatched."`
		Reason     string `json:"reason,omitempty" doc:"Why not, when it is not"`
		Since      string `json:"since,omitempty" doc:"The oldest play on record, RFC3339 UTC. A title in a library before this may have plays that are not on record."`
		LastReadAt string `json:"last_read_at,omitempty" doc:"RFC3339 UTC"`
		Plays      int64  `json:"plays"`
	}
}

func rfc3339(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func toServerBody(s plays.Server) *serverBody {
	return &serverBody{
		Configured:     s.Configured,
		Kind:           "plex",
		Name:           s.Name,
		URL:            s.URL,
		TokenSet:       s.Configured,
		LastReadAt:     rfc3339(s.LastReadAt),
		LastReadOK:     s.LastReadOK,
		LastError:      s.LastError,
		LastFullReadAt: rfc3339(s.LastFullReadAt),
	}
}

// RegisterPlayRoutes registers the media server, play history, people and
// coverage endpoints.
func RegisterPlayRoutes(api huma.API, deps PlayDeps) {
	huma.Register(api, huma.Operation{
		OperationID: "get-server",
		Method:      http.MethodGet,
		Path:        "/api/v1/server",
		Summary:     "Get the media server connection",
		Tags:        []string{"Media server"},
	}, func(ctx context.Context, _ *struct{}) (*serverOutput, error) {
		s, err := deps.Plays.GetServer(ctx)
		if err != nil {
			return nil, huma.NewError(http.StatusInternalServerError, "could not load the media server", err)
		}
		return &serverOutput{Body: toServerBody(s)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-server",
		Method:      http.MethodPut,
		Path:        "/api/v1/server",
		Summary:     "Set the media server connection",
		Description: "Checks that a Plex server answers at the address and accepts the token, saves both, and starts reading its history.",
		Tags:        []string{"Media server"},
	}, func(ctx context.Context, in *updateServerInput) (*serverOutput, error) {
		s, err := deps.Plays.SetServer(ctx, in.Body.URL, in.Body.Token)
		var invalid plays.InvalidServerError
		if errors.As(err, &invalid) {
			return nil, huma.NewError(http.StatusUnprocessableEntity, invalid.Reason)
		}
		if err != nil {
			return nil, huma.NewError(http.StatusInternalServerError, "could not save the media server", err)
		}
		if deps.Collector != nil {
			deps.Collector.ReadNow()
		}
		return &serverOutput{Body: toServerBody(s)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "read-history",
		Method:        http.MethodPost,
		Path:          "/api/v1/server/read",
		Summary:       "Read all of the media server's history now",
		Description:   "Runs in the background. Plays already on record are left alone.",
		Tags:          []string{"Media server"},
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, _ *struct{}) (*readOutput, error) {
		s, err := deps.Plays.GetServer(ctx)
		if err != nil {
			return nil, huma.NewError(http.StatusInternalServerError, "could not load the media server", err)
		}
		if !s.Configured {
			return nil, huma.NewError(http.StatusConflict, "Set up a media server first.")
		}
		if deps.Collector != nil {
			deps.Collector.ReadNow()
		}
		out := &readOutput{}
		out.Body.Message = "Reading the history."
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-plays",
		Method:      http.MethodGet,
		Path:        "/api/v1/plays",
		Summary:     "List plays, newest first",
		Tags:        []string{"Plays"},
	}, func(ctx context.Context, in *listPlaysInput) (*listPlaysOutput, error) {
		rows, total, err := deps.Plays.List(ctx, plays.Filter{
			PersonID: in.PersonID, Kind: in.Kind, Search: in.Search, Page: in.Page, PerPage: in.PerPage,
		})
		if err != nil {
			return nil, huma.NewError(http.StatusInternalServerError, "could not list plays", err)
		}
		out := &listPlaysOutput{}
		out.Body.Plays = make([]playBody, 0, len(rows))
		for _, p := range rows {
			out.Body.Plays = append(out.Body.Plays, playBody{
				ID:             p.ID,
				WatchedAt:      rfc3339(p.WatchedAt),
				PersonID:       p.PersonID,
				PersonName:     p.PersonName,
				Kind:           p.Kind,
				Title:          p.Title,
				Year:           p.Year,
				ShowTitle:      p.ShowTitle,
				Season:         p.Season,
				Episode:        p.Episode,
				TMDBID:         p.TMDBID,
				ShowTMDBID:     p.ShowTMDBID,
				Matched:        p.Matched,
				PlayerName:     p.PlayerName,
				PlayerPlatform: p.PlayerPlatform,
				TitleID:        p.TitleID,
				ShowKey:        p.ShowKey,
				Poster:         p.Poster,
			})
		}
		out.Body.Total = total
		out.Body.Page = in.Page
		out.Body.PerPage = in.PerPage
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-people",
		Method:      http.MethodGet,
		Path:        "/api/v1/people",
		Summary:     "List the people in the history",
		Tags:        []string{"Plays"},
	}, func(ctx context.Context, _ *struct{}) (*listPeopleOutput, error) {
		rows, err := deps.Plays.People(ctx)
		if err != nil {
			return nil, huma.NewError(http.StatusInternalServerError, "could not list people", err)
		}
		out := &listPeopleOutput{}
		out.Body.People = make([]personBody, 0, len(rows))
		for _, p := range rows {
			out.Body.People = append(out.Body.People, personBody{
				ID: p.ID, Name: p.Name, Plays: p.Plays, LastWatchedAt: rfc3339(p.LastWatchedAt),
			})
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-coverage",
		Method:      http.MethodGet,
		Path:        "/api/v1/coverage",
		Summary:     "Whether the play record can be relied on",
		Description: "For anything that would act on a title never having been played.",
		Tags:        []string{"Plays"},
	}, func(ctx context.Context, _ *struct{}) (*coverageOutput, error) {
		c, err := deps.Plays.Coverage(ctx)
		if err != nil {
			return nil, huma.NewError(http.StatusInternalServerError, "could not work out coverage", err)
		}
		out := &coverageOutput{}
		out.Body.Trusted = c.Trusted
		out.Body.Reason = c.Reason
		out.Body.Since = rfc3339(c.Since)
		out.Body.LastReadAt = rfc3339(c.LastReadAt)
		out.Body.Plays = c.Plays
		return out, nil
	})
}
