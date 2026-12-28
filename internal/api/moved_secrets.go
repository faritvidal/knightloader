package api

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/mediahook"
	"github.com/junkerderprovinz/knightloader/internal/playback"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// sealedRow is a row of the settings whose secret lies in the credential
// store, under the service and id it is kept by.
type sealedRow struct{ service, id, server string }

func sealedRows(s settings.Settings) []sealedRow {
	var out []sealedRow
	for _, u := range s.UsenetServers {
		port := u.Port
		switch {
		case port == 0 && u.TLS:
			port = 563
		case port == 0:
			port = 119
		}
		out = append(out, sealedRow{settings.UsenetService, settings.UsenetServerID(u.ID),
			fmt.Sprintf("%s:%d tls=%t", strings.ToLower(strings.TrimSpace(u.Host)), port, u.TLS)})
	}
	for _, x := range s.UsenetIndexers {
		out = append(out, sealedRow{settings.IndexerService, settings.UsenetServerID(x.ID), originOf(x.URL)})
	}
	for _, h := range s.MediaHooks {
		out = append(out, sealedRow{mediahook.Service, mediahook.HookID(h.ID), originOf(h.URL)})
	}
	for _, p := range s.PlaybackServers {
		out = append(out, sealedRow{playback.Service, playback.ServerID(p.ID), originOf(p.URL)})
	}
	return out
}

func originOf(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Scheme + "://" + u.Host)
}

// dropMovedSecrets forgets the secret of every row that next points at another
// server than prev did. The settings never show the secret, so a caller who
// may save them could otherwise have it sent to a server of their own.
func dropMovedSecrets(a *app.App, prev, next settings.Settings) error {
	stored := sealedRows(prev)
	for _, row := range sealedRows(next) {
		if slices.Contains(stored, row) || !slices.Contains(a.Accounts.AccountIDs(row.service), row.id) {
			continue
		}
		if err := a.Accounts.SetCredential(row.service, row.id, accounts.Credential{}); err != nil {
			return err
		}
	}
	return nil
}
