package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/mediahook"
	"github.com/junkerderprovinz/knightloader/internal/playback"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

func TestASealedSecretStaysWithTheServerItWasSavedFor(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, service, field string
		row, renamed, moved  map[string]any
	}{
		{"usenet server", settings.UsenetService, "usenetServers",
			map[string]any{"id": "one", "host": "news.example", "tls": true, "connections": 4},
			map[string]any{"id": "one", "host": "news.example", "port": 563, "tls": true, "connections": 8},
			map[string]any{"id": "one", "host": "other.example", "tls": true, "connections": 4}},
		{"usenet server without TLS", settings.UsenetService, "usenetServers",
			map[string]any{"id": "one", "host": "news.example", "tls": true, "connections": 4},
			map[string]any{"id": "one", "host": "News.example", "tls": true, "connections": 4},
			map[string]any{"id": "one", "host": "news.example", "connections": 4}},
		{"indexer", settings.IndexerService, "usenetIndexers",
			map[string]any{"id": "one", "name": "Idx", "url": "https://idx.example/api"},
			map[string]any{"id": "one", "name": "Index", "url": "https://idx.example/api"},
			map[string]any{"id": "one", "name": "Idx", "url": "https://other.example/api"}},
		{"media hook", mediahook.Service, "mediaHooks",
			map[string]any{"id": "one", "url": "http://plex.example:32400/refresh", "method": "POST", "headerName": "X-Plex-Token"},
			map[string]any{"id": "one", "url": "http://plex.example:32400/refresh/2", "method": "POST", "headerName": "X-Plex-Token"},
			map[string]any{"id": "one", "url": "http://other.example:32400/refresh", "method": "POST", "headerName": "X-Plex-Token"}},
		{"media server", playback.Service, "playbackServers",
			map[string]any{"id": "one", "name": "Plex", "kind": "plex", "url": "http://plex.example:32400"},
			map[string]any{"id": "one", "name": "Films", "kind": "plex", "url": "http://plex.example:32400"},
			map[string]any{"id": "one", "name": "Plex", "kind": "plex", "url": "http://other.example:32400"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			srv, a := testServer(t)
			t.Cleanup(srv.Close)
			save := func(method string, row map[string]any) {
				t.Helper()
				body := map[string]any{c.field: []any{row}}
				if method == http.MethodPut {
					raw, err := json.Marshal(a.Settings.Get())
					if err != nil {
						t.Fatal(err)
					}
					whole := map[string]any{}
					if err := json.Unmarshal(raw, &whole); err != nil {
						t.Fatal(err)
					}
					whole[c.field] = body[c.field]
					body = whole
				}
				if code, answer := postJSON(t, method, srv.URL+"/api/settings", body); code != http.StatusOK {
					t.Fatalf("%s with %v = %d %s", method, row, code, answer)
				}
			}
			held := func() bool { return slices.Contains(a.Accounts.AccountIDs(c.service), "one") }
			for _, method := range []string{http.MethodPatch, http.MethodPut} {
				save(method, c.row)
				if err := a.Accounts.SetCredential(c.service, "one", accounts.Credential{Username: "me", Password: "pw", APIKey: "key"}); err != nil {
					t.Fatal(err)
				}
				save(method, c.renamed)
				if !held() {
					t.Errorf("%s: the secret went with a change that keeps the server", method)
				}
				save(method, c.moved)
				if held() {
					t.Errorf("%s: the secret stayed with a row that points at another server", method)
				}
			}
		})
	}
}
