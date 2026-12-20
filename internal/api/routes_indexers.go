package api

// The Newznab indexers: the accounts page lists, stores, deletes and tests
// them, and the link collector searches them and adds a result. A row is a
// settings entry plus an API key sealed in accounts.Store; the listing says
// only whether a key is stored, and a search hands out ids, never the links
// that carry the key.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/newznab"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

type indexerRow struct {
	settings.UsenetIndexer
	HasKey bool `json:"hasKey"`
}

// indexerBody is one save or test. A key of accounts.Redacted keeps the
// stored one.
type indexerBody struct {
	settings.UsenetIndexer
	APIKey string `json:"apiKey"`
}

func registerIndexers(reg *Registry, a *app.App) {
	reg.Add(http.MethodGet, "/api/usenet/indexers",
		"the Newznab indexers the link collector searches, with whether an API key is stored for each, never the key",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, indexerRows(a))
		})

	reg.Add(http.MethodPost, "/api/usenet/indexers",
		"store or replace one Newznab indexer and seal its API key; an empty id adds a new indexer, and the key placeholder keeps the stored key",
		func(w http.ResponseWriter, r *http.Request) {
			var body indexerBody
			if !decodeJSON(w, r, &body) {
				return
			}
			cfg := a.Settings.Get()
			x, key := cleanIndexer(body)
			if x.ID == "" {
				x.ID = newIndexerID(cfg.UsenetIndexers, x.URL)
			}
			if err := x.Validate(); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			next := make([]settings.UsenetIndexer, 0, len(cfg.UsenetIndexers)+1)
			replaced := false
			for _, s := range cfg.UsenetIndexers {
				if s.ID == x.ID {
					s, replaced = x, true
				}
				next = append(next, s)
			}
			if !replaced {
				next = append(next, x)
			}
			preview := cfg
			preview.UsenetIndexers = next
			if err := preview.ValidateUsenetIndexers(); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if key == accounts.Redacted {
				if _, err := a.StoredIndexerKey(x); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
			}
			// The key first: a sealed key no row names is inert.
			if err := a.SetIndexerKey(x.ID, key); err != nil {
				http.Error(w, "the API key could not be sealed into the credential store ("+err.Error()+
					"). Check that KnightLoader's data directory is writable, then save again.", http.StatusInternalServerError)
				return
			}
			if err := saveIndexers(a, next); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, indexerRows(a))
		})

	reg.Add(http.MethodDelete, "/api/usenet/indexers/{id}",
		"delete one Newznab indexer and the API key sealed for it",
		func(w http.ResponseWriter, r *http.Request) {
			id := settings.UsenetServerID(r.PathValue("id"))
			cfg := a.Settings.Get()
			next := make([]settings.UsenetIndexer, 0, len(cfg.UsenetIndexers))
			for _, s := range cfg.UsenetIndexers {
				if s.ID != id {
					next = append(next, s)
				}
			}
			if len(next) == len(cfg.UsenetIndexers) {
				http.Error(w, "id: no indexer is stored under that name", http.StatusNotFound)
				return
			}
			if err := saveIndexers(a, next); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if err := a.RemoveIndexerKey(id); err != nil {
				http.Error(w, "the indexer is gone but its API key could not be removed from the credential store ("+
					err.Error()+"). Check that KnightLoader's data directory is writable.", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})

	reg.Add(http.MethodPost, "/api/usenet/indexers/test",
		"ask a Newznab indexer as the form has it, stored or not, what it can do; stores nothing",
		func(w http.ResponseWriter, r *http.Request) {
			var body indexerBody
			if !decodeJSON(w, r, &body) {
				return
			}
			x, key := cleanIndexer(body)
			if x.ID == "" {
				x.ID = "test"
			}
			if err := x.Validate(); err != nil {
				writeJSON(w, map[string]any{"ok": false, "detail": err.Error()})
				return
			}
			if err := a.TestUsenetIndexer(r.Context(), x, key); err != nil {
				writeJSON(w, map[string]any{"ok": false, "detail": err.Error()})
				return
			}
			writeJSON(w, map[string]any{"ok": true, "detail": "the indexer answered"})
		})

	reg.Add(http.MethodGet, "/api/usenet/search",
		"search every switched-on Newznab indexer for q, optionally with mode tv or movie and cat, a comma list of Newznab categories; without q it only names the indexers. Results carry an id for POST /api/usenet/search/add",
		func(w http.ResponseWriter, r *http.Request) {
			v := r.URL.Query()
			q := newznab.Query{Text: v.Get("q")}
			switch newznab.Mode(v.Get("mode")) {
			case newznab.ModeTV:
				q.Mode = newznab.ModeTV
			case newznab.ModeMovie:
				q.Mode = newznab.ModeMovie
			}
			for _, c := range strings.Split(v.Get("cat"), ",") {
				if n, err := strconv.Atoi(strings.TrimSpace(c)); err == nil && n > 0 {
					q.Categories = append(q.Categories, n)
				}
			}
			writeJSON(w, a.SearchIndexers(r.Context(), q))
		})

	reg.Add(http.MethodPost, "/api/usenet/search/add",
		"fetch the .nzb of a search result by its id and queue it for the own Usenet servers, TorBox, Premiumize.me or Deepbrid, as an uploaded .nzb",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				ID      string `json:"id"`
				Package string `json:"package"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			res, err := a.AddIndexerResult(r.Context(), body.ID, body.Package)
			var nzErr *newznab.Error
			switch {
			case errors.Is(err, app.ErrResultGone):
				writeRefusal(w, http.StatusGone, "resultGone", err.Error(), nil)
			case errors.Is(err, app.ErrNZBNeedsUsenet):
				writeRefusal(w, http.StatusServiceUnavailable, "noUsenet", err.Error(), nil)
			case errors.As(err, &nzErr):
				writeRefusal(w, http.StatusBadGateway, "indexer."+nzErr.Code, err.Error(),
					map[string]string{"indexer": nzErr.Indexer, "detail": nzErr.Detail})
			case err != nil:
				http.Error(w, "the .nzb could not be queued: "+err.Error(), http.StatusInternalServerError)
			default:
				service, _ := a.UsenetService()
				writeJSONStatus(w, http.StatusAccepted, map[string]any{
					"kind":     "nzb",
					"handedTo": "usenet",
					"name":     res.Title,
					"service":  service,
					"own":      service == a.OwnUsenetServers().Label(),
				})
			}
		})
}

func indexerRows(a *app.App) []indexerRow {
	list := a.Settings.Get().UsenetIndexers
	rows := make([]indexerRow, 0, len(list))
	for _, x := range list {
		rows = append(rows, indexerRow{UsenetIndexer: x, HasKey: a.IndexerHasKey(x.ID)})
	}
	return rows
}

// cleanIndexer trims what a form sends. A key pasted into the address as its
// apikey argument moves to the key field, so it is sealed rather than stored
// in the settings in the clear.
func cleanIndexer(b indexerBody) (settings.UsenetIndexer, string) {
	x := b.UsenetIndexer
	key := strings.TrimSpace(b.APIKey)
	x.ID = settings.UsenetServerID(x.ID)
	x.Name = strings.TrimSpace(x.Name)
	x.URL = strings.TrimSpace(x.URL)
	if u, err := url.Parse(x.URL); err == nil {
		q := u.Query()
		if k := q.Get("apikey"); k != "" {
			if key == "" || key == accounts.Redacted {
				key = k
			}
			q.Del("apikey")
			u.RawQuery = q.Encode()
			x.URL = u.String()
		}
		if x.Name == "" {
			x.Name = u.Hostname()
		}
	}
	return x, key
}

// newIndexerID names a new row after its host, with a number added when
// another row has that name.
func newIndexerID(existing []settings.UsenetIndexer, addr string) string {
	base := "indexer"
	if u, err := url.Parse(addr); err == nil {
		if id := settings.UsenetServerID(u.Hostname()); id != "" {
			base = id[:min(len(id), 60)]
		}
	}
	taken := map[string]bool{}
	for _, s := range existing {
		taken[s.ID] = true
	}
	id := base
	for n := 2; taken[id]; n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	return id
}

func saveIndexers(a *app.App, list []settings.UsenetIndexer) error {
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	_, err = a.PatchSettings(map[string]json.RawMessage{"usenetIndexers": raw})
	return err
}
