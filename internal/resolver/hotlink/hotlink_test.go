package hotlink

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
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

func TestEveryLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"https://hotlink.cc/071dkq9enriv":                                "https://hotlink.cc/071dkq9enriv",
		"https://hotlink.cc/kwm9xwouzrv2/Heart_of_Stone__2001_.avi":      "https://hotlink.cc/kwm9xwouzrv2",
		"http://www.hotlink.cc/3I8BWMB2GO9U.html":                        "https://hotlink.cc/3i8bwmb2go9u",
		"https://hotlink.cc/folder/c0d18e22-4402-11e9-a73f-4c72b9e6bb68": "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page holds the second form under the site's own op with its
// countdown straight away.
func TestHotlinksOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t)})
}

func TestTheSecondFormGoesInUnderTheSitesOwnOp(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "a.zip", Body: make([]byte, 1024)})
	c := xfs.NewClient(Site, srv.URL, srv.Client())
	ctx := context.Background()

	p, err := c.Open(ctx, c.NewSession(), link)
	if err == nil {
		p, err = p.Send(ctx, xfs.Input{})
	}

	if err != nil || p.Direct == "" {
		t.Fatalf("the download ended in %+v, %v", p, err)
	}
	if got := srv.Posts()[0]; got.Get("op") != "download_orig" || got.Get("hash") == "" || got.Get("mode") != "o" || got.Has("method_premium") && got.Get("method_premium") != "" {
		t.Errorf("the form went in as %v, want the site's op with its hash, free", got)
	}
}

func TestAVideoIsNamedAndHeldBackForPremium(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("k3m9x2p7q1ab", xfstest.File{Name: "Heart_of_Stone__2001_.avi", Body: make([]byte, 3<<20), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	p, err := c.Open(context.Background(), c.NewSession(), link)

	if !errors.Is(err, xfs.ErrPremiumOnly) || p == nil || p.Name != "Heart_of_Stone__2001_.avi" || p.Size != 3<<20 {
		t.Errorf("Open = %+v, %v; want the named video held back for premium", p, err)
	}
}

// The script works the hash out over some 1.7 million rounds of 32-bit
// arithmetic, so every figure here was checked against the same loop in Java.
func TestTheScriptChecksHashIsWorkedOutAsTheScriptDoes(t *testing.T) {
	for seed, want := range map[int32]int32{0: 489, 1: 856, 40: 35, 123456: 520, 2147483647: 218, -5: 677, 987654321: 721} {
		if got := jhash(seed); got != want {
			t.Errorf("jhash(%d) = %d, want %d", seed, got, want)
		}
	}
}

func TestThePageBehindTheScriptCheckIsRead(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ck, err := r.Cookie("__jhash_"); err == nil {
			got = append(got, ck.Value)
			fmt.Fprint(w, `<span><i class="glyphicon glyphicon-download"></i> John Wick.zip</span><span class="btn btn-primary">Filesize <b>156.6 MB</b></span>
<form name="F1" method="POST" action=""><input type="hidden" name="op" value="download_orig"><input type="hidden" name="id" value="071dkq9enriv"><input type="hidden" name="hash" value="h"></form>`)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "__js_p_", Value: "40,1800,0,0,0", Path: "/"})
		fmt.Fprint(w, `<script>setTimeout(function(){window.location.reload()}, 1 * 1000);</script>`)
	}))
	defer srv.Close()
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	p, err := c.Open(context.Background(), c.NewSession(), "https://hotlink.cc/071dkq9enriv")

	if err != nil || p.Name != "John Wick.zip" {
		t.Fatalf("Open = %+v, %v; want the file page behind the check", p, err)
	}
	if len(got) != 1 || got[0] != "35" {
		t.Errorf("the page was asked for with the hashes %v, want the seed's 35", got)
	}
}
