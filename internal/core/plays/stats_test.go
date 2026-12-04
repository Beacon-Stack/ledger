package plays

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	dbgen "github.com/beacon-stack/tracker/internal/db/generated"
)

// The env's clock is Tuesday 1 December 2026, 12:00 UTC. threePlays are
// Dana's two episodes of Slow Horses (02:00 Tuesday and 16:00 Monday) and
// Sam's Heat (06:00 Monday).

func TestRead_StoresPictures(t *testing.T) {
	e := newEnv(t)
	e.connect(t)
	e.threePlays()
	e.read(t, false)

	plays := e.list(t, Filter{})
	if got := plays[0].Poster; got != "/library/metadata/300/thumb/1700000003" {
		t.Errorf("an episode's poster = %q; want the show's", got)
	}
	if plays[0].ShowKey != "300" {
		t.Errorf("episode ShowKey = %q", plays[0].ShowKey)
	}
	if got := plays[2].Poster; got != "/library/metadata/100/thumb/1700000001" {
		t.Errorf("a movie's poster = %q", got)
	}
}

func TestRead_FullReadFillsPicturesStoredWithout(t *testing.T) {
	e := newEnv(t)
	e.connect(t)
	e.threePlays()
	e.read(t, false)

	// As a title stored before pictures were recorded.
	movie := e.list(t, Filter{Kind: "movie"})[0]
	if err := e.svc.q.SetTitleArtwork(context.Background(), dbgen.SetTitleArtworkParams{ID: movie.TitleID}); err != nil {
		t.Fatal(err)
	}
	if got := e.list(t, Filter{Kind: "movie"})[0].Poster; got != "" {
		t.Fatalf("poster after clearing = %q", got)
	}

	e.read(t, false)
	if got := e.list(t, Filter{Kind: "movie"})[0].Poster; got != "" {
		t.Errorf("an ordinary read looked pictures up: %q", got)
	}
	e.read(t, true)
	if got := e.list(t, Filter{Kind: "movie"})[0].Poster; got != "/library/metadata/100/thumb/1700000001" {
		t.Errorf("poster after a full read = %q", got)
	}
}

func TestStats(t *testing.T) {
	e := newEnv(t)
	e.connect(t)
	e.threePlays()
	e.read(t, false)

	st, err := e.svc.Stats(context.Background(), StatsFilter{})
	if err != nil {
		t.Fatal(err)
	}
	// Heat runs 120 minutes; each episode 48 (and a bit, dropped).
	if st.Total != (Amount{Plays: 3, Minutes: 216}) || st.Movies != (Amount{1, 120}) || st.Episodes != (Amount{2, 96}) {
		t.Errorf("totals = %+v movies %+v episodes %+v", st.Total, st.Movies, st.Episodes)
	}
	if st.Titles != 2 {
		t.Errorf("Titles = %d; want 2 (one movie, one show)", st.Titles)
	}
	if st.BucketUnit != "day" || len(st.Buckets) != 2 ||
		st.Buckets[0].Start != "2026-11-30" || st.Buckets[0].Movies.Plays != 1 || st.Buckets[0].Episodes.Plays != 1 ||
		st.Buckets[1].Start != "2026-12-01" || st.Buckets[1].Episodes.Plays != 1 {
		t.Errorf("buckets = %+v", st.Buckets)
	}
	if st.Weekdays[0].Plays() != 2 || st.Weekdays[1].Plays() != 1 {
		t.Errorf("weekdays = %+v; want 2 on Monday, 1 on Tuesday", st.Weekdays)
	}
	if st.Hours[2].Plays() != 1 || st.Hours[6].Plays() != 1 || st.Hours[16].Plays() != 1 {
		t.Errorf("hours = %+v", st.Hours)
	}

	if len(st.TopShows) != 1 || st.TopShows[0].Title != "Slow Horses" || st.TopShows[0].Key != "300" ||
		st.TopShows[0].Amount.Plays != 2 || len(st.TopShows[0].People) != 1 || st.TopShows[0].People[0] != "Dana" ||
		st.TopShows[0].Poster != "/library/metadata/300/thumb/1700000003" {
		t.Errorf("top shows = %+v", st.TopShows)
	}
	if len(st.TopMovies) != 1 || st.TopMovies[0].Title != "Heat" || st.TopMovies[0].Year != 1995 || st.TopMovies[0].Key == "" {
		t.Errorf("top movies = %+v", st.TopMovies)
	}
	if len(st.People) != 2 || st.People[0].Name != "Dana" || st.People[0].Episodes != 2 || st.People[1].Name != "Sam" || st.People[1].Movies != 1 {
		t.Errorf("people = %+v", st.People)
	}
	if len(st.Players) != 2 || st.Players[0].Name != "Phone" || st.Players[0].Amount.Plays != 2 {
		t.Errorf("players = %+v", st.Players)
	}
	// A show watched twice appears once, newest first.
	if len(st.Recent) != 2 || st.Recent[0].Title != "Slow Horses" || st.Recent[0].Kind != "show" ||
		st.Recent[1].Title != "Heat" || st.Recent[1].Kind != "movie" {
		t.Errorf("recent = %+v", st.Recent)
	}
}

func TestStats_CountsDaysInTheGivenTimeZone(t *testing.T) {
	e := newEnv(t)
	e.connect(t)
	e.threePlays()
	e.read(t, false)

	// Five hours behind UTC, all three plays fall on Monday, the last at
	// nine in the evening.
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	st, err := e.svc.Stats(context.Background(), StatsFilter{Loc: ny})
	if err != nil {
		t.Fatal(err)
	}
	if st.Weekdays[0].Plays() != 3 || st.Hours[21].Plays() != 1 {
		t.Errorf("weekdays = %+v hours[21] = %+v", st.Weekdays, st.Hours[21])
	}
	if st.Buckets[0].Start != "2026-11-30" || st.Buckets[0].Plays() != 3 {
		t.Errorf("buckets = %+v", st.Buckets)
	}
}

func TestStats_PeriodAndPerson(t *testing.T) {
	e := newEnv(t)
	e.connect(t)
	e.threePlays()
	e.read(t, false)
	ctx := context.Background()

	// Today only: the one episode from two in the morning.
	st, err := e.svc.Stats(ctx, StatsFilter{Days: 1})
	if err != nil {
		t.Fatal(err)
	}
	if st.Total.Plays != 1 || len(st.Buckets) != 1 || len(st.TopMovies) != 0 {
		t.Errorf("one day = %+v", st)
	}

	// A long period is counted in weeks starting on Monday, with the
	// empty weeks present.
	st, err = e.svc.Stats(ctx, StatsFilter{Days: 90})
	if err != nil {
		t.Fatal(err)
	}
	last := st.Buckets[len(st.Buckets)-1]
	if st.BucketUnit != "week" || len(st.Buckets) != 14 || last.Start != "2026-11-30" || last.Plays() != 3 {
		t.Errorf("90 days: unit %s, %d buckets, last %+v", st.BucketUnit, len(st.Buckets), last)
	}

	var sam string
	for _, p := range st.People {
		if p.Name == "Sam" {
			sam = p.ID
		}
	}
	st, err = e.svc.Stats(ctx, StatsFilter{PersonID: sam})
	if err != nil {
		t.Fatal(err)
	}
	if st.Total.Plays != 1 || len(st.TopShows) != 0 || len(st.People) != 1 {
		t.Errorf("Sam's stats = %+v", st)
	}
}

func TestMovieAndShow(t *testing.T) {
	e := newEnv(t)
	e.connect(t)
	e.threePlays()
	e.read(t, false)
	ctx := context.Background()

	show, err := e.svc.Show(ctx, "300")
	if err != nil {
		t.Fatal(err)
	}
	if show.Kind != "show" || show.Title != "Slow Horses" || show.TMDBID != 95480 || show.Amount.Plays != 2 ||
		show.Art != "/library/metadata/300/art/1700000003" || len(show.Viewings) != 2 {
		t.Errorf("show = %+v", show)
	}
	if len(show.Episodes) != 2 || show.Episodes[0].Episode != 1 || show.Episodes[0].Title != "Failure's Contagious" ||
		show.Episodes[1].Episode != 2 || show.Episodes[1].People[0] != "Dana" {
		t.Errorf("episodes = %+v", show.Episodes)
	}

	heat := e.list(t, Filter{Kind: "movie"})[0]
	movie, err := e.svc.Movie(ctx, heat.TitleID)
	if err != nil {
		t.Fatal(err)
	}
	if movie.Kind != "movie" || movie.Title != "Heat" || movie.Year != 1995 || movie.TMDBID != 949 ||
		len(movie.Viewings) != 1 || movie.Viewings[0].PersonName != "Sam" || movie.Viewings[0].PlayerName != "Living Room TV" {
		t.Errorf("movie = %+v", movie)
	}

	// An episode's id is not a movie, and an unknown show is not found.
	ep := e.list(t, Filter{Kind: "episode"})[0]
	if _, err := e.svc.Movie(ctx, ep.TitleID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Movie(an episode) = %v; want ErrNotFound", err)
	}
	if _, err := e.svc.Show(ctx, "999"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Show(unknown) = %v; want ErrNotFound", err)
	}
}

func TestNow(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	if got, err := e.svc.Now(ctx); err != nil || len(got) != 0 {
		t.Fatalf("Now() with no server = %v, %v", got, err)
	}

	e.connect(t)
	e.plex.Lock()
	e.plex.Sessions = `
<Video ratingKey="302" sessionKey="12" type="episode" title="Work Drinks" grandparentTitle="Slow Horses" grandparentRatingKey="300" parentIndex="1" index="2" duration="2912163" viewOffset="728000" thumb="/library/metadata/302/thumb/1" grandparentThumb="/library/metadata/300/thumb/3" art="/library/metadata/300/art/3">
  <Media videoResolution="1080" />
  <User id="2" title="Dana" />
  <Player title="Phone" platform="iOS" product="Plex for iOS" state="paused" />
  <TranscodeSession videoDecision="transcode" />
</Video>
<Track ratingKey="900" sessionKey="13" type="track" title="A Song"><User id="1" title="Sam" /></Track>`
	e.plex.Unlock()

	got, err := e.svc.Now(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("Now() = %+v; want the one episode", got)
	}
	p := got[0]
	if p.Title != "Work Drinks" || p.ShowTitle != "Slow Horses" || p.Season != 1 || p.Episode != 2 ||
		p.PersonName != "Dana" || p.PlayerName != "Phone" || p.State != "paused" || !p.Transcoding || p.Resolution != "1080" ||
		p.Position != 728*time.Second || p.Poster != "/library/metadata/300/thumb/3" || p.Art != "/library/metadata/300/art/3" {
		t.Errorf("playing = %+v", p)
	}

	// Asked again straight away, the media server is not.
	if _, err := e.svc.Now(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.plex.Count("/status/sessions"); n != 1 {
		t.Errorf("session requests = %d; want 1", n)
	}
	e.now = e.now.Add(nowFor)
	if _, err := e.svc.Now(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.plex.Count("/status/sessions"); n != 2 {
		t.Errorf("session requests after the wait = %d; want 2", n)
	}
}

func TestImage(t *testing.T) {
	e := newEnv(t)
	e.connect(t)
	ctx := context.Background()

	// Nothing but a library item's poster or background is asked for.
	for _, path := range []string{
		"", "/", "/library/metadata/1/thumb/2/../../../../accounts", "/accounts",
		"/library/metadata/1/thumb/2?X-Plex-Token=x", "http://example.com/library/metadata/1/thumb/2",
		"/library/metadata/abc/thumb/2", "/library/metadata/1/file/2",
	} {
		if _, _, err := e.svc.Image(ctx, path, ImagePoster); !errors.Is(err, ErrBadImage) {
			t.Errorf("Image(%q) = %v; want ErrBadImage", path, err)
		}
	}
	if _, _, err := e.svc.Image(ctx, "/library/metadata/1/thumb/2", "huge"); !errors.Is(err, ErrBadImage) {
		t.Errorf("Image(size huge) = %v; want ErrBadImage", err)
	}
	if n := e.plex.Count("/photo/:/transcode"); n != 0 {
		t.Fatalf("refused pictures reached the media server %d times", n)
	}

	data, ctype, err := e.svc.Image(ctx, "/library/metadata/100/thumb/1700000001", ImagePoster)
	if err != nil {
		t.Fatal(err)
	}
	if ctype != "image/png" || !bytes.HasPrefix(data, []byte("\x89PNG")) {
		t.Errorf("Image() = %q, %d bytes", ctype, len(data))
	}
	e.plex.Lock()
	asked := append([]string(nil), e.plex.Pictures...)
	e.plex.Unlock()
	if len(asked) != 1 || asked[0] != "/library/metadata/100/thumb/1700000001@300x450" {
		t.Errorf("asked the media server for %v", asked)
	}

	// The second time it comes from memory.
	if _, _, err := e.svc.Image(ctx, "/library/metadata/100/thumb/1700000001", ImagePoster); err != nil {
		t.Fatal(err)
	}
	if n := e.plex.Count("/photo/:/transcode"); n != 1 {
		t.Errorf("picture requests = %d; want 1", n)
	}
}

// Every column of every chart lists exactly the plays its bar counted.
func TestSlice_MatchesTheBars(t *testing.T) {
	e := newEnv(t)
	e.connect(t)
	e.threePlays()
	e.read(t, false)
	ctx := context.Background()
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range []StatsFilter{{}, {Loc: ny}, {Days: 1}, {Days: 90}, {Days: 90, Loc: ny}} {
		st, err := e.svc.Stats(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		count := func(sf SliceFilter) int {
			t.Helper()
			sf.StatsFilter = f
			got, err := e.svc.Slice(ctx, sf)
			if err != nil {
				t.Fatal(err)
			}
			return len(got)
		}
		for _, b := range st.Buckets {
			if got := count(SliceFilter{Bucket: b.Start}); got != b.Plays() {
				t.Errorf("%+v bucket %s: %d plays listed, bar shows %d", f, b.Start, got, b.Plays())
			}
		}
		for i, d := range st.Weekdays {
			if got := count(SliceFilter{Weekday: &i}); got != d.Plays() {
				t.Errorf("%+v weekday %d: %d plays listed, bar shows %d", f, i, got, d.Plays())
			}
		}
		for i, h := range st.Hours {
			if got := count(SliceFilter{Hour: &i}); got != h.Plays() {
				t.Errorf("%+v hour %d: %d plays listed, bar shows %d", f, i, got, h.Plays())
			}
		}
	}

	// What a listed play carries.
	monday := 0
	got, err := e.svc.Slice(ctx, SliceFilter{Weekday: &monday})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ShowTitle != "Slow Horses" || got[0].ShowKey != "300" || got[0].PersonName != "Dana" ||
		got[0].Poster != "/library/metadata/300/thumb/1700000003" || got[1].Title != "Heat" || got[1].TitleID == "" {
		t.Errorf("Monday's plays = %+v", got)
	}
}
