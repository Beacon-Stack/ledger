package plays

import (
	"context"
	"errors"
	"time"
)

const (
	// readEvery is how often the recent history is read.
	readEvery = 5 * time.Minute
	// fullReadEvery is how often all of it is read again, to pick up
	// anything an ordinary read missed.
	fullReadEvery = 24 * time.Hour
)

// Collector keeps the record up to date in the background.
type Collector struct {
	svc  *Service
	wake chan bool
}

// NewCollector creates a Collector for svc.
func NewCollector(svc *Service) *Collector {
	return &Collector{svc: svc, wake: make(chan bool, 1)}
}

// ReadNow asks for a read of the whole history as soon as possible and
// returns at once. A request made while one is already waiting is dropped.
func (c *Collector) ReadNow() {
	select {
	case c.wake <- true:
	default:
	}
}

// Queued reports whether a read asked for with ReadNow is still waiting to
// start.
func (c *Collector) Queued() bool { return len(c.wake) > 0 }

// Run reads the history when it starts, every few minutes after, and
// whenever ReadNow is called, until ctx is cancelled.
func (c *Collector) Run(ctx context.Context) {
	ticker := time.NewTicker(readEvery)
	defer ticker.Stop()

	c.read(ctx, false)
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.wake:
			c.read(ctx, true)
		case <-ticker.C:
			c.read(ctx, false)
		}
	}
}

func (c *Collector) read(ctx context.Context, full bool) {
	if !full {
		srv, err := c.svc.GetServer(ctx)
		if err == nil && srv.Configured && c.svc.now().Sub(srv.LastFullReadAt) > fullReadEvery {
			full = true
		}
	}
	_, err := c.svc.Read(ctx, full)
	if err == nil || errors.Is(err, ErrNoServer) || ctx.Err() != nil {
		return
	}
	c.svc.logger.Warn("reading the play history failed", "error", err)
}
