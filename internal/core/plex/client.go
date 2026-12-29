// Package plex reads what Ledger needs from a Plex Media Server: its
// play history, the details of a played item, and the names of the
// accounts and devices the history refers to by number.
package plex

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/beacon-stack/ledger/internal/safedialer"
)

// ErrNotFound is returned for an item the server no longer has.
var ErrNotFound = errors.New("plex: item not found")

// ErrUnauthorized is returned when the server refuses the token.
var ErrUnauthorized = errors.New("plex: the server refused the token")

// pageSize is how many history entries are asked for per request.
const pageSize = 500

// maxBody caps how much of one answer is read.
const maxBody = 32 << 20

// Client talks to one Plex server.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
	observe Observer
}

// New returns a client for the server at baseURL (see CleanURL). A nil
// httpClient uses one that may reach addresses on the local network, where
// a Plex server normally is.
func New(baseURL, token string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second, Transport: safedialer.LANTransport()}
	}
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), token: token, http: httpClient}
}

// CleanURL reduces what a person pasted to the server's address. People
// copy the address from the browser, which gives
// http://192.168.1.10:32400/web/index.html#!/; only the scheme, host and
// port are the server.
func CleanURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("the server address is empty")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("%q is not a server address; use one like http://192.168.1.10:32400", raw)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("the server address must start with http:// or https://")
	}
	return u.Scheme + "://" + u.Host, nil
}

// get fetches path and decodes the XML answer into out. request is what
// the observer is told was asked for.
func (c *Client) get(ctx context.Context, request, path string, header map[string]string, out any) error {
	start := time.Now()
	err := c.fetch(ctx, path, header, out)
	c.observed(request, start, err)
	return err
}

func (c *Client) fetch(ctx context.Context, path string, header map[string]string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("plex: building request: %w", err)
	}
	req.Header.Set("X-Plex-Token", c.token)
	req.Header.Set("Accept", "application/xml")
	for k, v := range header {
		req.Header.Set(k, v)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		// The error text of a failed request includes its URL, which
		// never holds the token: that travels in a header.
		return fmt.Errorf("plex: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return ErrUnauthorized
	case http.StatusNotFound:
		return ErrNotFound
	default:
		return statusError{what: pathOnly(path), code: resp.StatusCode}
	}

	if err := xml.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(out); err != nil {
		return fmt.Errorf("plex: reading the answer from %s: %w", pathOnly(path), err)
	}
	return nil
}

func pathOnly(path string) string {
	p, _, _ := strings.Cut(path, "?")
	return p
}

// Server is what a Plex server says about itself.
type Server struct {
	Name      string
	MachineID string
	Version   string
}

// Identify asks the server who it is. It is also the connection test: an
// answer that is not a Plex server's fails.
func (c *Client) Identify(ctx context.Context) (Server, error) {
	var root struct {
		XMLName   xml.Name `xml:"MediaContainer"`
		Name      string   `xml:"friendlyName,attr"`
		MachineID string   `xml:"machineIdentifier,attr"`
		Version   string   `xml:"version,attr"`
	}
	start := time.Now()
	err := c.fetch(ctx, "/", nil, &root)
	if err == nil && root.MachineID == "" {
		err = errors.New("plex: the address answered, but not as a Plex server")
	}
	c.observed(RequestIdentify, start, err)
	if err != nil {
		return Server{}, err
	}
	return Server{Name: root.Name, MachineID: root.MachineID, Version: root.Version}, nil
}

// Play is one entry of the server's play history: one completed playback.
type Play struct {
	// HistoryKey is the server's id for the entry.
	HistoryKey string
	// RatingKey is the server's id for the item played. Empty when the
	// server has forgotten it.
	RatingKey string
	// Kind is "movie", "episode", or something Ledger does not record
	// ("track", "clip").
	Kind      string
	Title     string
	ShowTitle string // episodes
	Season    int    // episodes
	Episode   int    // episodes
	WatchedAt time.Time
	AccountID int64
	DeviceID  int64
}

type historyPage struct {
	XMLName   xml.Name `xml:"MediaContainer"`
	Size      int      `xml:"size,attr"`
	TotalSize int      `xml:"totalSize,attr"`
	// The history answers with Video elements (and Track for music),
	// not the Metadata elements of Plex's JSON.
	Videos []struct {
		HistoryKey       string `xml:"historyKey,attr"`
		RatingKey        string `xml:"ratingKey,attr"`
		Type             string `xml:"type,attr"`
		Title            string `xml:"title,attr"`
		GrandparentTitle string `xml:"grandparentTitle,attr"`
		ParentIndex      int    `xml:"parentIndex,attr"`
		Index            int    `xml:"index,attr"`
		ViewedAt         int64  `xml:"viewedAt,attr"`
		AccountID        int64  `xml:"accountID,attr"`
		DeviceID         int64  `xml:"deviceID,attr"`
	} `xml:"Video"`
}

// History returns the plays since the given time, newest first; a zero
// time means all of them.
func (c *Client) History(ctx context.Context, since time.Time) ([]Play, error) {
	path := "/status/sessions/history/all?sort=viewedAt:desc"
	if !since.IsZero() {
		path += "&viewedAt%3E=" + strconv.FormatInt(since.Unix(), 10)
	}

	var plays []Play
	for start := 0; ; start += pageSize {
		var page historyPage
		err := c.get(ctx, RequestHistory, path, map[string]string{
			"X-Plex-Container-Start": strconv.Itoa(start),
			"X-Plex-Container-Size":  strconv.Itoa(pageSize),
		}, &page)
		if err != nil {
			return nil, err
		}
		for _, v := range page.Videos {
			plays = append(plays, Play{
				HistoryKey: v.HistoryKey,
				RatingKey:  v.RatingKey,
				Kind:       v.Type,
				Title:      v.Title,
				ShowTitle:  v.GrandparentTitle,
				Season:     v.ParentIndex,
				Episode:    v.Index,
				WatchedAt:  time.Unix(v.ViewedAt, 0).UTC(),
				AccountID:  v.AccountID,
				DeviceID:   v.DeviceID,
			})
		}
		// Size counts every entry on the page, music included, so it is
		// what says whether there is another page.
		if page.Size < pageSize || start+page.Size >= page.TotalSize {
			return plays, nil
		}
	}
}

// Item is what the server knows about a movie, episode or show.
type Item struct {
	RatingKey     string
	Kind          string
	Title         string
	Year          int
	ShowTitle     string
	ShowRatingKey string
	Season        int
	Episode       int
	Duration      time.Duration
	TMDBID        int64
	TVDBID        int64
	IMDBID        string
	// Paths of the item's pictures on the server, for Image. Thumb is the
	// item's own (a movie's or show's poster, an episode's still),
	// ShowThumb the show's poster for an episode, Art the wide
	// background (the show's, for an episode).
	Thumb     string
	ShowThumb string
	Art       string
}

type itemXML struct {
	RatingKey            string `xml:"ratingKey,attr"`
	Type                 string `xml:"type,attr"`
	Title                string `xml:"title,attr"`
	Year                 int    `xml:"year,attr"`
	GrandparentTitle     string `xml:"grandparentTitle,attr"`
	GrandparentRatingKey string `xml:"grandparentRatingKey,attr"`
	ParentIndex          int    `xml:"parentIndex,attr"`
	Index                int    `xml:"index,attr"`
	Duration             int64  `xml:"duration,attr"`
	GUID                 string `xml:"guid,attr"`
	Thumb                string `xml:"thumb,attr"`
	Art                  string `xml:"art,attr"`
	GrandparentThumb     string `xml:"grandparentThumb,attr"`
	GrandparentArt       string `xml:"grandparentArt,attr"`
	Guids                []struct {
		ID string `xml:"id,attr"`
	} `xml:"Guid"`
}

// Item looks up one item by its rating key. It returns ErrNotFound when
// the server no longer has it.
func (c *Client) Item(ctx context.Context, ratingKey string) (Item, error) {
	if !validRatingKey(ratingKey) {
		return Item{}, fmt.Errorf("plex: %q is not a rating key", ratingKey)
	}
	// A movie or episode comes back as a Video element, a show as a
	// Directory.
	var page struct {
		XMLName     xml.Name  `xml:"MediaContainer"`
		Videos      []itemXML `xml:"Video"`
		Directories []itemXML `xml:"Directory"`
	}
	if err := c.get(ctx, RequestItem, "/library/metadata/"+ratingKey+"?includeGuids=1", nil, &page); err != nil {
		return Item{}, err
	}
	found := append(page.Videos, page.Directories...)
	if len(found) == 0 {
		return Item{}, ErrNotFound
	}
	x := found[0]

	item := Item{
		RatingKey:     x.RatingKey,
		Kind:          x.Type,
		Title:         x.Title,
		Year:          x.Year,
		ShowTitle:     x.GrandparentTitle,
		ShowRatingKey: x.GrandparentRatingKey,
		Season:        x.ParentIndex,
		Episode:       x.Index,
		Duration:      time.Duration(x.Duration) * time.Millisecond,
		Thumb:         x.Thumb,
		ShowThumb:     x.GrandparentThumb,
		Art:           x.Art,
	}
	if x.GrandparentArt != "" {
		item.Art = x.GrandparentArt
	}
	for _, g := range x.Guids {
		scheme, id, ok := strings.Cut(g.ID, "://")
		if !ok {
			continue
		}
		switch scheme {
		case "tmdb":
			item.TMDBID, _ = strconv.ParseInt(id, 10, 64)
		case "tvdb":
			item.TVDBID, _ = strconv.ParseInt(id, 10, 64)
		case "imdb":
			item.IMDBID = id
		}
	}
	// Libraries on the old TMDB agent carry the id in the guid attribute:
	// com.plexapp.agents.themoviedb://12345?lang=en
	if item.TMDBID == 0 {
		if _, rest, ok := strings.Cut(x.GUID, "themoviedb://"); ok {
			id, _, _ := strings.Cut(rest, "?")
			item.TMDBID, _ = strconv.ParseInt(id, 10, 64)
		}
	}
	return item, nil
}

// validRatingKey reports whether key is safe to place in a request path.
// Plex rating keys are numbers.
func validRatingKey(key string) bool {
	if key == "" || len(key) > 20 {
		return false
	}
	for _, r := range key {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// Account is a person known to the server.
type Account struct {
	ID   int64
	Name string
}

// Accounts lists the server's accounts.
func (c *Client) Accounts(ctx context.Context) ([]Account, error) {
	var page struct {
		XMLName  xml.Name `xml:"MediaContainer"`
		Accounts []struct {
			ID   int64  `xml:"id,attr"`
			Name string `xml:"name,attr"`
		} `xml:"Account"`
	}
	if err := c.get(ctx, RequestAccounts, "/accounts", nil, &page); err != nil {
		return nil, err
	}
	out := make([]Account, 0, len(page.Accounts))
	for _, a := range page.Accounts {
		out = append(out, Account{ID: a.ID, Name: a.Name})
	}
	return out, nil
}

// Device is a player known to the server.
type Device struct {
	ID       int64
	Name     string
	Platform string
}

// Devices lists the players the server has seen.
func (c *Client) Devices(ctx context.Context) ([]Device, error) {
	var page struct {
		XMLName xml.Name `xml:"MediaContainer"`
		Devices []struct {
			ID       int64  `xml:"id,attr"`
			Name     string `xml:"name,attr"`
			Platform string `xml:"platform,attr"`
		} `xml:"Device"`
	}
	if err := c.get(ctx, RequestDevices, "/devices", nil, &page); err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(page.Devices))
	for _, d := range page.Devices {
		out = append(out, Device{ID: d.ID, Name: d.Name, Platform: d.Platform})
	}
	return out, nil
}

// imagePath is the only shape of picture path Image will ask the server
// for: an item's poster or background, as Item and Sessions return them.
var imagePath = regexp.MustCompile(`^/library/metadata/\d{1,20}/(thumb|art)/\d{1,20}$`)

// ValidImagePath reports whether path is a picture path Image accepts.
func ValidImagePath(path string) bool { return imagePath.MatchString(path) }

// maxImage caps how large a picture is accepted.
const maxImage = 4 << 20

// Image fetches the picture at path (from Item or Sessions), scaled by
// the server to fit width by height, and returns it with its content type.
func (c *Client) Image(ctx context.Context, path string, width, height int) ([]byte, string, error) {
	if !ValidImagePath(path) {
		return nil, "", fmt.Errorf("plex: %q is not a picture path", path)
	}
	start := time.Now()
	data, ctype, err := c.fetchImage(ctx, path, width, height)
	c.observed(RequestImage, start, err)
	return data, ctype, err
}

func (c *Client) fetchImage(ctx context.Context, path string, width, height int) ([]byte, string, error) {
	q := url.Values{}
	q.Set("width", strconv.Itoa(width))
	q.Set("height", strconv.Itoa(height))
	q.Set("minSize", "1")
	q.Set("upscale", "1")
	q.Set("url", path)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/photo/:/transcode?"+q.Encode(), nil)
	if err != nil {
		return nil, "", fmt.Errorf("plex: building request: %w", err)
	}
	req.Header.Set("X-Plex-Token", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("plex: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return nil, "", ErrUnauthorized
	case http.StatusNotFound:
		return nil, "", ErrNotFound
	default:
		return nil, "", statusError{what: "the picture request", code: resp.StatusCode}
	}
	ctype := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ctype, "image/") {
		return nil, "", fmt.Errorf("plex: the picture request answered with %q", ctype)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImage+1))
	if err != nil {
		return nil, "", fmt.Errorf("plex: reading the picture: %w", err)
	}
	if len(data) > maxImage {
		return nil, "", errors.New("plex: the picture is too large")
	}
	return data, ctype, nil
}

// Session is something playing on the server right now.
type Session struct {
	// Key is the server's id for the playback session.
	Key           string
	RatingKey     string
	Kind          string // "movie", "episode", or something else
	Title         string
	Year          int
	ShowTitle     string
	ShowRatingKey string
	Season        int
	Episode       int
	Duration      time.Duration
	Position      time.Duration
	Thumb         string
	ShowThumb     string
	Art           string
	AccountID     int64
	PersonName    string
	PlayerName    string
	Platform      string
	// State is "playing", "paused" or "buffering".
	State string
	// Transcoding is true when the server is converting the video for
	// the player rather than sending the file as it is.
	Transcoding bool
	Resolution  string
}

// Sessions lists what is playing now.
func (c *Client) Sessions(ctx context.Context) ([]Session, error) {
	var page struct {
		XMLName xml.Name `xml:"MediaContainer"`
		Videos  []struct {
			itemXML
			SessionKey string `xml:"sessionKey,attr"`
			ViewOffset int64  `xml:"viewOffset,attr"`
			User       struct {
				ID    int64  `xml:"id,attr"`
				Title string `xml:"title,attr"`
			} `xml:"User"`
			Player struct {
				Title    string `xml:"title,attr"`
				Platform string `xml:"platform,attr"`
				Product  string `xml:"product,attr"`
				State    string `xml:"state,attr"`
			} `xml:"Player"`
			Transcode *struct {
				VideoDecision string `xml:"videoDecision,attr"`
			} `xml:"TranscodeSession"`
			Media []struct {
				VideoResolution string `xml:"videoResolution,attr"`
			} `xml:"Media"`
		} `xml:"Video"`
	}
	if err := c.get(ctx, RequestSessions, "/status/sessions", nil, &page); err != nil {
		return nil, err
	}
	out := make([]Session, 0, len(page.Videos))
	for _, v := range page.Videos {
		s := Session{
			Key:           v.SessionKey,
			RatingKey:     v.RatingKey,
			Kind:          v.Type,
			Title:         v.Title,
			Year:          v.Year,
			ShowTitle:     v.GrandparentTitle,
			ShowRatingKey: v.GrandparentRatingKey,
			Season:        v.ParentIndex,
			Episode:       v.Index,
			Duration:      time.Duration(v.Duration) * time.Millisecond,
			Position:      time.Duration(v.ViewOffset) * time.Millisecond,
			Thumb:         v.Thumb,
			ShowThumb:     v.GrandparentThumb,
			Art:           v.Art,
			AccountID:     v.User.ID,
			PersonName:    v.User.Title,
			PlayerName:    v.Player.Title,
			Platform:      v.Player.Platform,
			State:         v.Player.State,
			Transcoding:   v.Transcode != nil && v.Transcode.VideoDecision == "transcode",
		}
		if v.GrandparentArt != "" {
			s.Art = v.GrandparentArt
		}
		if s.PlayerName == "" {
			s.PlayerName = v.Player.Product
		}
		if len(v.Media) > 0 {
			s.Resolution = v.Media[0].VideoResolution
		}
		out = append(out, s)
	}
	return out, nil
}
