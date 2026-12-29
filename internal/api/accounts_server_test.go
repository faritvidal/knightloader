package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/app"
)

func TestTheKeyOfOneOwnServerIsForgotten(t *testing.T) {
	t.Parallel()
	a, _, _, _, owner := groupServer(t)
	for _, account := range []string{"sftp://nas.example", "ftp://nas.example"} {
		if status, out := owner(http.MethodPost, "/api/accounts", `{"service":"remotefs","account":"`+account+`","username":"me","password":"pw"}`); status != http.StatusNoContent {
			t.Fatalf("%s answered %d: %s", account, status, out)
		}
	}
	file := filepath.Join(a.DataDir, "known_hosts")
	const key = " ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGKmZhbpvO3wJOYr6Z0AkLHFqTqmKqzyqzyqzyqzyqzy\n"
	if err := os.WriteFile(file, []byte("nas.example"+key+"box.example"+key), 0o600); err != nil {
		t.Fatal(err)
	}
	known := func() map[string]bool {
		_, out := owner(http.MethodGet, "/api/accounts", "")
		var rows []app.AccountState
		if err := json.Unmarshal(out, &rows); err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, row := range rows {
			if row.Server != nil {
				got[row.Account] = row.Server.KeyKnown
			}
		}
		return got
	}
	if got := known(); len(got) != 2 || !got["sftp://nas.example:22"] || got["ftp://nas.example:21"] {
		t.Errorf("remembered keys before: %v", got)
	}
	if status, out := owner(http.MethodPost, "/api/accounts/forget-key", `{"account":"sftp://nas.example:22"}`); status != http.StatusNoContent {
		t.Fatalf("forgetting answered %d: %s", status, out)
	}
	if got := known(); got["sftp://nas.example:22"] {
		t.Error("the key is still remembered")
	}
	if left, _ := os.ReadFile(file); !strings.HasPrefix(string(left), "box.example") {
		t.Errorf("the file holds %q", left)
	}
}

func TestAnOwnServerThatCannotBeOneIsRefused(t *testing.T) {
	t.Parallel()
	_, _, _, _, owner := groupServer(t)
	for _, call := range [][2]string{
		{"/api/accounts", `{"service":"remotefs","account":"gopher://nas.example","username":"me","password":"pw"}`},
		{"/api/accounts", `{"service":"remotefs","account":"sftp://nas.example:99999","username":"me","password":"pw"}`},
		{"/api/accounts/forget-key", `{"account":"sftp://nas.example:22"}`},
	} {
		if status, out := owner(http.MethodPost, call[0], call[1]); status != http.StatusBadRequest {
			t.Errorf("%s answered %d: %s", call[1], status, out)
		}
	}
}
