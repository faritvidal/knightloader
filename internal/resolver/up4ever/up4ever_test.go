package up4ever

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs/xfstest"
)

//go:embed testdata/*.html
var testdata embed.FS

func pages(t *testing.T) fs.FS {
	sub, err := fs.Sub(testdata, "testdata")
	if err != nil {
		t.Fatal(err)
	}
	return sub
}

func TestEveryDomainAndLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"http://www.up-4ever.net/Q8W2N5X7C4VB":             "https://up-4ever.net/q8w2n5x7c4vb",
		"https://up-4ever.net/q8w2n5x7c4vb":                "https://up-4ever.net/q8w2n5x7c4vb",
		"https://www.up-4ever.net/q8w2n5x7c4vb/a.txt.html": "https://up-4ever.net/q8w2n5x7c4vb",
		"https://www.up-4ever.net/?op=registration":        "",
		"https://up-4ever.net/q8w2n5x7c4v":                 "",
		"https://up-4ever.org/q8w2n5x7c4vb":                "https://up-4ever.net/q8w2n5x7c4vb",
		"https://upload-4ever.com/q8w2n5x7c4vb":            "https://up-4ever.net/q8w2n5x7c4vb",
		"https://up-4.net/q8w2n5x7c4vb":                    "https://up-4ever.net/q8w2n5x7c4vb",
		"https://up-4ever.net/premium/":                    "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page writes the size in a chip under the name, and the free form
// behind it counts down and asks for a Turnstile check.
func TestUp4eversOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}

func TestTheFreeFormSaysNoAdBlockerIsRunning(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("q8w2n5x7c4vb", xfstest.File{Name: "badger.rar", Body: make([]byte, 1024)})
	c := xfs.NewClient(Site, srv.URL, srv.Client())
	ctx := context.Background()

	p, err := c.Open(ctx, c.NewSession(), link)
	for step := 0; err == nil && p.Direct == "" && step < 3; step++ {
		p, err = p.Send(ctx, xfs.Input{})
	}
	if err != nil || p.Direct == "" {
		t.Fatalf("the free download ended in %v", err)
	}
	posts := srv.Posts()
	last := posts[len(posts)-1]
	if last.Get("op") != "download2" || last.Get("adblock_detected") != "0" || last.Get("adblock_gate") != "0" {
		t.Errorf("the free form went in as %v, want no ad blocker", last)
	}
}
