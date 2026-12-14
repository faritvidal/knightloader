package app

// The Newznab indexers the link collector searches: their API keys, sealed in
// accounts.Store as the Usenet servers' logins are, the test on the accounts
// page, the search across every switched-on indexer and the add that hands a
// result's .nzb to the Usenet queue.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/newznab"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/knightloader/internal/usenet"
)

// indexerTimeout is how long a search waits for any one indexer. The slowest
// public ones answer in a few seconds, and the phone app stops waiting for a
// call through the relay after 15.
const indexerTimeout = 10 * time.Second

var (
	hitsMu      sync.Mutex
	indexerHits = map[*App]*newznab.Hits{}
)

// hits is the results this App's searches found, kept an hour so a result can
// still be added after a while on the page.
func (a *App) hits() *newznab.Hits {
	hitsMu.Lock()
	defer hitsMu.Unlock()
	h := indexerHits[a]
	if h == nil {
		h = newznab.NewHits(time.Hour, 5000)
		indexerHits[a] = h
	}
	return h
}

// IndexerHasKey reports whether an API key is sealed for the indexer id.
func (a *App) IndexerHasKey(id string) bool {
	cred, _ := a.Accounts.GetCredential(settings.IndexerService, id)
	return cred.APIKey != ""
}

// SetIndexerKey seals an indexer's API key. accounts.Redacted keeps the stored
// one and an empty key removes it.
func (a *App) SetIndexerKey(id, key string) error {
	prev, _ := a.Accounts.GetCredential(settings.IndexerService, id)
	cred := accounts.Credential{APIKey: strings.TrimSpace(key)}.WithSecretsFrom(prev)
	return a.Accounts.SetCredential(settings.IndexerService, id, cred)
}

// RemoveIndexerKey drops an indexer's sealed key.
func (a *App) RemoveIndexerKey(id string) error {
	return a.Accounts.SetCredential(settings.IndexerService, id, accounts.Credential{})
}

// ErrIndexerAddressChanged is a form that keeps the stored key while it names
// another address than the one the key was saved for.
var ErrIndexerAddressChanged = errors.New("apiKey: the indexer's address changed, so enter the API key again")

// StoredIndexerKey is what a key of accounts.Redacted stands for in a form for
// x: the key stored for x.ID, as long as x keeps the address it was saved for.
func (a *App) StoredIndexerKey(x settings.UsenetIndexer) (string, error) {
	prev, _ := a.Accounts.GetCredential(settings.IndexerService, x.ID)
	if prev.APIKey == "" {
		return "", nil
	}
	for _, stored := range a.Settings.Get().UsenetIndexers {
		if stored.ID == x.ID && stored.URL == x.URL {
			return prev.APIKey, nil
		}
	}
	return "", ErrIndexerAddressChanged
}

// TestUsenetIndexer asks x what it can do with key, storing nothing.
func (a *App) TestUsenetIndexer(ctx context.Context, x settings.UsenetIndexer, key string) error {
	if key == accounts.Redacted {
		var err error
		if key, err = a.StoredIndexerKey(x); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, indexerTimeout)
	defer cancel()
	return newznab.New(newznab.Indexer{ID: x.ID, Name: x.Name, URL: x.URL, APIKey: key}, nil).Caps(ctx)
}

// indexerClients are the switched-on indexers with their keys.
func (a *App) indexerClients() []*newznab.Client {
	var out []*newznab.Client
	for _, x := range a.Settings.Get().UsenetIndexers {
		if !x.Enabled {
			continue
		}
		cred, _ := a.Accounts.GetCredential(settings.IndexerService, x.ID)
		out = append(out, newznab.New(newznab.Indexer{ID: x.ID, Name: x.Name, URL: x.URL, APIKey: cred.APIKey}, nil))
	}
	return out
}

// IndexerSearch is what a search found: the indexers it asked, the results
// newest first, and the indexers that failed.
type IndexerSearch struct {
	Indexers []string          `json:"indexers"`
	Results  []newznab.Result  `json:"results"`
	Failures []newznab.Failure `json:"failures"`
}

// SearchIndexers asks every switched-on indexer for q. Without text it only
// names the indexers it would ask.
func (a *App) SearchIndexers(ctx context.Context, q newznab.Query) IndexerSearch {
	out := IndexerSearch{Indexers: []string{}, Results: []newznab.Result{}, Failures: []newznab.Failure{}}
	for _, x := range a.Settings.Get().UsenetIndexers {
		if x.Enabled {
			out.Indexers = append(out.Indexers, x.Name)
		}
	}
	q.Text = strings.TrimSpace(q.Text)
	if q.Text == "" || len(out.Indexers) == 0 {
		return out
	}
	out.Results, out.Failures = newznab.SearchAll(ctx, a.indexerClients(), q, indexerTimeout)
	a.hits().Remember(out.Results)
	return out
}

// ErrResultGone is an id no search of the last hour found.
var ErrResultGone = errors.New("this result is no longer known, so search again")

// AddIndexerResult fetches the .nzb of the result id and queues it for the
// first Usenet account that takes it, as an uploaded .nzb is. It returns the
// result it added.
func (a *App) AddIndexerResult(ctx context.Context, id, pkg string) (newznab.Result, error) {
	r, ok := a.hits().Find(id)
	if !ok {
		return r, ErrResultGone
	}
	var client *newznab.Client
	for _, x := range a.Settings.Get().UsenetIndexers {
		if x.ID == r.IndexerID {
			cred, _ := a.Accounts.GetCredential(settings.IndexerService, x.ID)
			client = newznab.New(newznab.Indexer{ID: x.ID, Name: x.Name, URL: x.URL, APIKey: cred.APIKey}, nil)
		}
	}
	if client == nil {
		return r, ErrResultGone
	}
	if _, ok := a.UsenetService(); !ok {
		return r, ErrNZBNeedsUsenet
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	data, err := client.FetchNZB(ctx, r.Link())
	if err != nil {
		return r, err
	}
	_, err = a.AddNZB(NZB{Name: r.Title, Data: data, Package: pkg, Origin: OriginContainer})
	if errors.Is(err, usenet.ErrNoService) {
		err = ErrNZBNeedsUsenet
	}
	return r, err
}
