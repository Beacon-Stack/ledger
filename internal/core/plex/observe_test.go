package plex

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Each way a request can end is told apart, since each has another cause:
// the network, the token, the server, or what answers at the address.
func TestObserver_Outcomes(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/library/metadata/1":
			_, _ = w.Write([]byte(`<MediaContainer><Video ratingKey="1" type="movie" title="Heat"/></MediaContainer>`))
		case "/library/metadata/2":
			w.WriteHeader(http.StatusNotFound)
		case "/library/metadata/3":
			w.WriteHeader(http.StatusUnauthorized)
		case "/library/metadata/4":
			w.WriteHeader(http.StatusBadGateway)
		case "/library/metadata/5":
			_, _ = w.Write([]byte("not xml"))
		case "/library/metadata/6":
			<-release
		default: // identify: XML, but no Plex server
			_, _ = w.Write([]byte(`<MediaContainer/>`))
		}
	}))
	defer srv.Close()
	defer close(release)

	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()

	var got []string
	observe := func(request, outcome string, took time.Duration) {
		if took <= 0 {
			t.Errorf("%s %s took %v", request, outcome, took)
		}
		got = append(got, request+" "+outcome)
	}
	client := New(srv.URL, "t", srv.Client())
	client.SetObserver(observe)
	ctx := context.Background()
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	short, cancelShort := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancelShort()

	for _, key := range []string{"1", "2", "3", "4", "5"} {
		_, _ = client.Item(ctx, key)
	}
	_, _ = client.Item(short, "6")
	_, _ = client.Item(canceled, "1")
	_, _ = client.Identify(ctx)
	away := New(gone.URL, "t", gone.Client())
	away.SetObserver(observe)
	_, _ = away.Sessions(ctx)
	// Refused before any request is made, so there is nothing to report.
	_, _ = client.Item(ctx, "../accounts")
	_, _, _ = client.Image(ctx, "/accounts", 1, 1)

	want := []string{
		"item ok", "item not_found", "item unauthorized", "item http_error", "item bad_answer",
		"item timeout", "item canceled", "identify bad_answer", "sessions unreachable",
	}
	if len(got) != len(want) {
		t.Fatalf("observed %q; want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("request %d = %q; want %q", i, got[i], want[i])
		}
	}
}
