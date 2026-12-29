package api

import (
	"errors"
	"maps"
	"net/http"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

const (
	// guessPause follows a wrong password and doubles with each further one,
	// up to maxGuessPause.
	guessPause    = time.Second
	maxGuessPause = 16 * time.Second
	// maxGuesses is how many checks may stand in line, each a request that is
	// held open.
	maxGuesses = 8
)

var errGuessesFull = errors.New("too many passwords are being tried, wait a moment")

// guesses slows down whoever tries the app's own password. One is checked at
// a time, so it holds for all callers together.
type guesses struct {
	// first replaces guessPause.
	first time.Duration

	line  atomic.Int32
	mu    sync.Mutex
	wrong int
}

// try runs check, which reports whether a password fits, and holds the next
// one back when it does not.
func (g *guesses) try(check func() (bool, error)) (bool, error) {
	defer g.line.Add(-1)
	if g.line.Add(1) > maxGuesses {
		return false, errGuessesFull
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	fits, err := check()
	switch {
	case fits:
		g.wrong = 0
	case err == nil:
		pause := guessPause
		if g.first > 0 {
			pause = g.first
		}
		time.Sleep(min(pause<<min(g.wrong, 8), maxGuessPause))
		g.wrong++
	}
	return fits, err
}

const (
	// maxGuessers is how many callers addressGuesses keeps apart.
	maxGuessers = 1024
	// maxOutsideGuesses is how many wrong guesses from the internet are checked
	// in each outsideWindow, from however many addresses they come.
	maxOutsideGuesses = 20
	outsideWindow     = time.Minute
)

// addressGuesses keeps a line of guesses for each caller, so a stranger who
// guesses holds up nobody at home. The checks themselves run one at a time,
// since each is made to be costly.
type addressGuesses struct {
	// first is each line's guesses.first.
	first time.Duration

	mu    sync.Mutex
	lines map[netip.Prefix]*callerLine
	asked int

	checking sync.Mutex
	// outside counts the wrong guesses from the internet since window began.
	outside int
	window  time.Time
}

// callerLine is one caller's line. last is the addressGuesses.asked of its
// newest guess.
type callerLine struct {
	guesses
	last int
}

func (g *addressGuesses) try(addr string, check func() (bool, error)) (bool, error) {
	a, _ := netip.ParseAddr(addr)
	a = a.Unmap().WithZone("")
	outside := httpx.ScopeOf(a) == httpx.ScopePublic
	return g.line(a).try(func() (bool, error) {
		g.checking.Lock()
		defer g.checking.Unlock()
		if outside && time.Since(g.window) > outsideWindow {
			g.window, g.outside = time.Now(), 0
		}
		if outside && g.outside >= maxOutsideGuesses {
			return false, errGuessesFull
		}
		fits, err := check()
		if outside && !fits && err == nil {
			g.outside++
		}
		return fits, err
	})
}

// line is the line of the caller at a. An IPv6 connection comes with a whole
// /64 to pick addresses from, so that counts as one caller.
func (g *addressGuesses) line(a netip.Addr) *guesses {
	caller, _ := a.Prefix(min(a.BitLen(), 64))
	g.mu.Lock()
	defer g.mu.Unlock()
	g.asked++
	l := g.lines[caller]
	if l == nil {
		if g.lines == nil {
			g.lines = map[netip.Prefix]*callerLine{}
		}
		if len(g.lines) >= maxGuessers {
			delete(g.lines, slices.MinFunc(slices.Collect(maps.Keys(g.lines)), func(a, b netip.Prefix) int {
				return g.lines[a].last - g.lines[b].last
			}))
		}
		l = &callerLine{guesses: guesses{first: g.first}}
		g.lines[caller] = l
	}
	l.last = g.asked
	return &l.guesses
}

// refuseGuess answers an error of try, if it is one.
func refuseGuess(w http.ResponseWriter, err error) bool {
	if !errors.Is(err, errGuessesFull) {
		return false
	}
	w.Header().Set("Retry-After", "5")
	writeRefusal(w, http.StatusTooManyRequests, "throttled", err.Error(), nil)
	return true
}
