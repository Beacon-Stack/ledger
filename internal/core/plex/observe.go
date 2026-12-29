package plex

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"time"
)

// What a request to the server was for, as an Observer is told.
const (
	RequestIdentify = "identify"
	RequestHistory  = "history"
	RequestItem     = "item"
	RequestAccounts = "accounts"
	RequestDevices  = "devices"
	RequestSessions = "sessions"
	RequestImage    = "image"
)

// Requests lists every kind of request.
var Requests = []string{
	RequestIdentify, RequestHistory, RequestItem, RequestAccounts, RequestDevices, RequestSessions, RequestImage,
}

// How a request ended, as an Observer is told.
const (
	OutcomeOK           = "ok"
	OutcomeNotFound     = "not_found"    // the item is gone from the server; not a fault
	OutcomeUnauthorized = "unauthorized" // the token was refused
	OutcomeHTTPError    = "http_error"   // any other status
	OutcomeBadAnswer    = "bad_answer"   // the answer could not be read or was not Plex's
	OutcomeTimeout      = "timeout"
	OutcomeUnreachable  = "unreachable"
	OutcomeCanceled     = "canceled" // Ledger gave up: a page was closed, or it is stopping
)

// Outcomes lists every way a request can end.
var Outcomes = []string{
	OutcomeOK, OutcomeNotFound, OutcomeUnauthorized, OutcomeHTTPError, OutcomeBadAnswer,
	OutcomeTimeout, OutcomeUnreachable, OutcomeCanceled,
}

// Observer is told of every request once it has ended: what it was for
// (one of Requests), how it ended (one of Outcomes) and how long it took,
// reading the answer included.
type Observer func(request, outcome string, took time.Duration)

// SetObserver makes the client report its requests to o. Call it before
// the first request.
func (c *Client) SetObserver(o Observer) { c.observe = o }

func (c *Client) observed(request string, start time.Time, err error) {
	if c.observe != nil {
		c.observe(request, outcomeOf(err), time.Since(start))
	}
}

// statusError is an answer with a status that has no error of its own.
type statusError struct {
	what string
	code int
}

func (e statusError) Error() string { return fmt.Sprintf("plex: %s answered %d", e.what, e.code) }

func outcomeOf(err error) string {
	var status statusError
	var network net.Error
	var transport *url.Error
	switch {
	case err == nil:
		return OutcomeOK
	case errors.Is(err, ErrNotFound):
		return OutcomeNotFound
	case errors.Is(err, ErrUnauthorized):
		return OutcomeUnauthorized
	case errors.As(err, &status):
		return OutcomeHTTPError
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &network) && network.Timeout():
		return OutcomeTimeout
	case errors.Is(err, context.Canceled):
		return OutcomeCanceled
	case errors.As(err, &transport):
		return OutcomeUnreachable
	}
	return OutcomeBadAnswer
}
