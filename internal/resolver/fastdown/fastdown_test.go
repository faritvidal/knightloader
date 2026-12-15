package fastdown

import (
	"context"
	"embed"
	"io/fs"
	"strconv"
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
		"https://down.fast-down.com/6mzwybkmi3f4":               "https://down.fast-down.com/6mzwybkmi3f4",
		"http://www.down.fast-down.com/6MZWYBKMI3F4/a.rar.html": "https://down.fast-down.com/6mzwybkmi3f4",
		"https://down.fast-down.com/6mzwybkmi3f4.html":          "https://down.fast-down.com/6mzwybkmi3f4",
		"https://down.fast-down.com/?op=registration":           "",
		"https://down.fast-down.com/6mzwybkmi3f":                "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestFastDownsOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}

func TestTheSecondFormGoesInWithTheNumberItsScriptPutsIn(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("6mzwybkmi3f4", xfstest.File{Name: "The.Pyx.1973.mkv", Body: make([]byte, 1024)})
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
	if n, err := strconv.Atoi(last.Get("ddon1")); last.Get("op") != "download2" || err != nil || n < 1 || n > 2041414 {
		t.Errorf("the second form went in as %v", last)
	}
}
