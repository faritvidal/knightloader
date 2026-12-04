package api

import (
	"strings"
	"testing"

	"github.com/junkerderprovinz/parleyport/kit/components"
)

func TestTheComponentsNameTheYggdrasilAndAgeTheBuildCarries(t *testing.T) {
	t.Parallel()
	srv, _ := testServer(t)
	defer srv.Close()

	var got []components.Component
	if code := getJSON(t, srv.URL+"/api/components/kit", &got); code != 200 {
		t.Fatalf("GET /api/components/kit = %d", code)
	}
	byName := map[string]components.Component{}
	for _, c := range got {
		byName[c.Name] = c
	}
	for _, name := range []string{"Yggdrasil", "age"} {
		c, ok := byName[name]
		if !ok {
			t.Errorf("%s is missing from %+v", name, got)
			continue
		}
		if !strings.HasPrefix(c.Version, "v") || c.RepoURL == "" || c.LicenseURL == "" {
			t.Errorf("%s = %+v, want the version from go.mod with its repository and licence", name, c)
		}
	}
}
