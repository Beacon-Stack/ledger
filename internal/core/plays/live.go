package plays

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/beacon-stack/ledger/internal/core/plex"
)

// Playing is something being watched right now.
type Playing struct {
	Key        string
	Kind       string // "movie" or "episode"
	Title      string
	Year       int
	ShowTitle  string
	Season     int
	Episode    int
	PersonName string
	PlayerName string
	Platform   string
	// State is "playing", "paused" or "buffering".
	State       string
	Position    time.Duration
	Duration    time.Duration
	Transcoding bool
	Resolution  string
	Poster      string
	Art         string
}

// nowFor is how long one answer about what is playing is reused, so
// several open pages cost the media server one request between them.
const nowFor = 5 * time.Second

type nowCache struct {
	mu      sync.Mutex
	at      time.Time
	playing []Playing
}

// Now lists what is playing on the media server. With no media server set
// up it is empty.
func (s *Service) Now(ctx context.Context) ([]Playing, error) {
	s.live.mu.Lock()
	defer s.live.mu.Unlock()
	if !s.live.at.IsZero() && s.now().Sub(s.live.at) < nowFor {
		s.metrics.cacheAsked(cacheNowPlaying, true)
		return s.live.playing, nil
	}

	srv, err := s.server(ctx)
	if errors.Is(err, ErrNoServer) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.metrics.cacheAsked(cacheNowPlaying, false)
	sessions, err := s.plexClient(srv.Url, srv.Token).Sessions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Playing, 0, len(sessions))
	for _, x := range sessions {
		if x.Kind != "movie" && x.Kind != "episode" {
			continue
		}
		out = append(out, Playing{
			Key: x.Key, Kind: x.Kind, Title: x.Title, Year: x.Year,
			ShowTitle: x.ShowTitle, Season: x.Season, Episode: x.Episode,
			PersonName: x.PersonName, PlayerName: x.PlayerName, Platform: x.Platform,
			State: x.State, Position: x.Position, Duration: x.Duration,
			Transcoding: x.Transcoding, Resolution: x.Resolution,
			Poster: poster(x.Kind, x.Thumb, x.ShowThumb), Art: x.Art,
		})
	}
	s.live.at, s.live.playing = s.now(), out
	return out, nil
}

// ImageSize is one of the sizes pictures are served in.
type ImageSize string

const (
	ImagePoster ImageSize = "poster" // upright, for a movie or show
	ImageArt    ImageSize = "art"    // wide background
)

func (z ImageSize) dimensions() (w, h int, ok bool) {
	switch z {
	case ImagePoster:
		return 300, 450, true
	case ImageArt:
		return 1280, 720, true
	}
	return 0, 0, false
}

// imageCacheMax is how many pictures are kept in memory. A poster is
// about 20 KB and a background about 120 KB.
const imageCacheMax = 300

type cachedImage struct {
	data  []byte
	ctype string
}

type imageCache struct {
	mu    sync.Mutex
	items map[string]cachedImage
}

func (c *imageCache) get(key string) (cachedImage, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	img, ok := c.items[key]
	return img, ok
}

func (c *imageCache) put(key string, img cachedImage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items == nil {
		c.items = map[string]cachedImage{}
	}
	if len(c.items) >= imageCacheMax {
		// Any one makes room; the browser keeps its own copies.
		for k := range c.items {
			delete(c.items, k)
			break
		}
	}
	c.items[key] = img
}

// size is how many pictures are kept and how many bytes they take.
func (c *imageCache) size() (items, bytes int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, img := range c.items {
		bytes += len(img.data)
	}
	return len(c.items), bytes
}

// ErrBadImage is returned for a picture path or size Image does not serve.
var ErrBadImage = errors.New("not a picture this server gives out")

// Image returns the media server's picture at path (a Poster or Art value
// from this package) in the given size, with its content type.
func (s *Service) Image(ctx context.Context, path string, size ImageSize) ([]byte, string, error) {
	w, h, ok := size.dimensions()
	if !ok || !plex.ValidImagePath(path) {
		return nil, "", ErrBadImage
	}
	key := string(size) + ":" + path
	if img, ok := s.images.get(key); ok {
		s.metrics.cacheAsked(cacheImages, true)
		return img.data, img.ctype, nil
	}
	srv, err := s.server(ctx)
	if err != nil {
		return nil, "", err
	}
	s.metrics.cacheAsked(cacheImages, false)
	data, ctype, err := s.plexClient(srv.Url, srv.Token).Image(ctx, path, w, h)
	if errors.Is(err, plex.ErrNotFound) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	s.images.put(key, cachedImage{data: data, ctype: ctype})
	return data, ctype, nil
}
