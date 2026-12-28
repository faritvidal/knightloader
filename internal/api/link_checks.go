package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"

	"golang.org/x/time/rate"
)

const (
	// linkChecksAtOnce is how many yt-dlp checks one caller has running, the
	// others waiting their turn.
	linkChecksAtOnce  = 2
	linkChecksAMinute = 30
	maxLinkCheckers   = 1024
)

var errLinkChecksFull = errors.New("too many links are being checked, wait a moment")

// linkChecks bounds what one caller has yt-dlp look at. The browser extension
// asks by itself about the pages somebody visits, so a page could otherwise
// have it started without end.
type linkChecks struct {
	mu      sync.Mutex
	callers map[string]*linkChecker
}

type linkChecker struct {
	rate  *rate.Limiter
	slots chan struct{}
}

// enter waits for a slot of caller's until ctx ends. leave gives it back.
func (l *linkChecks) enter(ctx context.Context, caller string) (leave func(), err error) {
	c := l.of(caller)
	if !c.rate.Allow() {
		return nil, errLinkChecksFull
	}
	select {
	case c.slots <- struct{}{}:
		return func() { <-c.slots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (l *linkChecks) of(caller string) *linkChecker {
	l.mu.Lock()
	defer l.mu.Unlock()
	if c, ok := l.callers[caller]; ok {
		return c
	}
	if l.callers == nil || len(l.callers) >= maxLinkCheckers {
		l.callers = map[string]*linkChecker{}
	}
	c := &linkChecker{
		rate:  rate.NewLimiter(rate.Limit(linkChecksAMinute)/60, linkChecksAMinute),
		slots: make(chan struct{}, linkChecksAtOnce),
	}
	l.callers[caller] = c
	return c
}

// checkerOf tells callers apart: a member of the group by its id, anybody else
// by address.
func checkerOf(r *http.Request) string {
	if m, ok := memberOf(r); ok {
		return m.ID
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return host
}
