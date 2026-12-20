package xfsapp

import (
	"context"
	"errors"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// prio puts the client below every debrid service and a login in
// JDownloader, and above JDownloader's own free mode, as the other free
// clients of our own.
const prio = 42

// Resolver claims the file links of its client's site and answers what is
// behind them.
type Resolver struct {
	Client *Client
}

var (
	_ resolver.Resolver  = Resolver{}
	_ resolver.Inspector = Resolver{}
)

func (r Resolver) site() *Site { return r.Client.site }

func (r Resolver) Info() resolver.Info { return resolver.Info{ID: r.site().ID, Prio: prio} }

func (r Resolver) Domains() []string { return []string{r.site().Host} }

func (r Resolver) Match(raw string) bool { return r.site().code(raw) != "" }

// Resolve says what to fetch without asking the site, over the one
// connection a free download gets. The backend takes the download's steps
// when it starts.
func (r Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := r.site().Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New(r.site().Name + ": not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL, Connections: 1}, nil
}

// InspectPause spaces the questions of one Inspect, so a long paste does not
// look like a crawler to the site. Tests shorten it.
var InspectPause = 500 * time.Millisecond

// Inspect asks the site about each link for its name, size and whether it is
// still there. A link that is no file of the site and a question that went
// unanswered get no opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	asked := false
	for i, raw := range urls {
		code := r.site().code(raw)
		if code == "" {
			continue
		}
		if asked {
			select {
			case <-ctx.Done():
				return out
			case <-time.After(InspectPause):
			}
		}
		asked = true
		a, err := r.Client.file(ctx, r.Client.hc, code, false)
		switch {
		case hoster.IsGone(err):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case a.File.Name != "":
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: a.File.Name, Size: int64(a.File.Bytes)}
		}
	}
	return out
}
