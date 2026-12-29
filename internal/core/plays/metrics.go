package plays

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/beacon-stack/ledger/internal/core/plex"
)

// Values of the cache label.
const (
	cacheImages     = "images"
	cacheNowPlaying = "now_playing"
)

// serviceMetrics counts what the Service does as it happens. A nil one
// does nothing.
type serviceMetrics struct {
	reads    *prometheus.CounterVec
	readTook *prometheus.HistogramVec
	reading  prometheus.Gauge
	seen     prometheus.Counter
	added    prometheus.Counter

	plexRequests *prometheus.CounterVec
	plexTook     *prometheus.HistogramVec
	// These two have no labels; they are vectors so that they are absent,
	// not 0, until the media server has been asked for something.
	plexReachable  *prometheus.GaugeVec
	plexLastAnswer *prometheus.GaugeVec

	cache *prometheus.CounterVec
}

// Instrument exposes the reads of the history, the requests to the media
// server and the use of the caches as metrics. Call it once, before the
// Service is used. reg is the app's metrics.Registry.Registerer().
func (s *Service) Instrument(reg prometheus.Registerer) {
	m := &serviceMetrics{
		reads: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ledger_history_reads_total",
			Help: "Reads of the media server's play history, by kind (recent, or full for all of it) and outcome (ok, failed).",
		}, []string{"kind", "outcome"}),
		readTook: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "ledger_history_read_duration_seconds",
			Help:    "How long a read of the play history took, failed ones included.",
			Buckets: []float64{0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 300, 900},
		}, []string{"kind"}),
		reading: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "ledger_history_read_running",
			Help: "1 while the play history is being read.",
		}),
		seen: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "ledger_history_plays_seen_total",
			Help: "Movie and episode plays the media server sent, those already on record included.",
		}),
		added: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "ledger_plays_added_total",
			Help: "Plays added to the record since Ledger started.",
		}),
		plexRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ledger_plex_requests_total",
			Help: "Requests to the Plex server, by what was asked for and outcome. not_found is an item deleted from Plex, not a fault.",
		}, []string{"request", "outcome"}),
		plexTook: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "ledger_plex_request_duration_seconds",
			Help:    "How long requests to the Plex server took, reading the answer included.",
			Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30},
		}, []string{"request"}),
		plexReachable: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "ledger_plex_reachable",
			Help: "1 when the Plex server answered the latest request, even with an error; 0 when it could not be reached or timed out. Absent until the first request.",
		}, nil),
		plexLastAnswer: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "ledger_plex_last_answer_timestamp_seconds",
			Help: "When the Plex server last answered a request, in Unix time. Absent until it has.",
		}, nil),
		cache: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ledger_cache_requests_total",
			Help: "Lookups in the in-memory caches (images, now_playing), by result; each miss is a request to the Plex server.",
		}, []string{"cache", "result"}),
	}

	// Every series is present from the start, so "never failed" reads as
	// 0 rather than as a missing series.
	for _, kind := range []string{"recent", "full"} {
		m.readTook.WithLabelValues(kind)
		for _, outcome := range []string{"ok", "failed"} {
			m.reads.WithLabelValues(kind, outcome)
		}
	}
	for _, request := range plex.Requests {
		for _, outcome := range plex.Outcomes {
			m.plexRequests.WithLabelValues(request, outcome)
		}
	}
	for _, name := range []string{cacheImages, cacheNowPlaying} {
		m.cache.WithLabelValues(name, "hit")
		m.cache.WithLabelValues(name, "miss")
	}

	reg.MustRegister(m.reads, m.readTook, m.reading, m.seen, m.added,
		m.plexRequests, m.plexTook, m.plexReachable, m.plexLastAnswer, m.cache,
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "ledger_image_cache_items",
			Help: "Pictures kept in memory.",
		}, func() float64 { items, _ := s.images.size(); return float64(items) }),
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "ledger_image_cache_bytes",
			Help: "Memory taken by the pictures kept in memory.",
		}, func() float64 { _, bytes := s.images.size(); return float64(bytes) }),
	)
	s.metrics = m
}

// readStarted notes that a read of the history has begun and returns what
// to call when it has ended.
func (m *serviceMetrics) readStarted(full bool) func(context.Context, ReadResult, error) {
	if m == nil {
		return func(context.Context, ReadResult, error) {}
	}
	start := time.Now()
	m.reading.Set(1)
	return func(ctx context.Context, res ReadResult, err error) {
		m.reading.Set(0)
		m.seen.Add(float64(res.Seen))
		m.added.Add(float64(res.Added))
		if err != nil && ctx.Err() != nil {
			// Cut short by shutdown, which says nothing about the server.
			return
		}
		kind, outcome := "recent", "ok"
		if full {
			kind = "full"
		}
		if err != nil {
			outcome = "failed"
		}
		m.reads.WithLabelValues(kind, outcome).Inc()
		m.readTook.WithLabelValues(kind).Observe(time.Since(start).Seconds())
	}
}

// plexRequest is the plex.Observer of every client the Service makes.
func (m *serviceMetrics) plexRequest(request, outcome string, took time.Duration) {
	if m == nil {
		return
	}
	m.plexRequests.WithLabelValues(request, outcome).Inc()
	m.plexTook.WithLabelValues(request).Observe(took.Seconds())

	switch {
	case outcome == plex.OutcomeCanceled:
		// Ledger gave up; the server may be fine.
	case request == plex.RequestIdentify && outcome != plex.OutcomeOK:
		// An address someone is trying out in Settings and that is not
		// saved, not the server in use.
	case outcome == plex.OutcomeTimeout, outcome == plex.OutcomeUnreachable:
		m.plexReachable.WithLabelValues().Set(0)
	default:
		m.plexReachable.WithLabelValues().Set(1)
		m.plexLastAnswer.WithLabelValues().Set(float64(time.Now().Unix()))
	}
}

func (m *serviceMetrics) cacheAsked(cache string, hit bool) {
	if m == nil {
		return
	}
	result := "miss"
	if hit {
		result = "hit"
	}
	m.cache.WithLabelValues(cache, result).Inc()
}
