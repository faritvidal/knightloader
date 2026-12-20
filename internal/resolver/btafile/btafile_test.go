package btafile

import (
	"context"
	"embed"
	"io/fs"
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
		"https://btafile.com/qj4ohm7nm4ns":                    "https://btafile.com/qj4ohm7nm4ns",
		"https://btafile.com/qj4ohm7nm4ns.html":               "https://btafile.com/qj4ohm7nm4ns",
		"http://www.btafile.com/QJ4OHM7NM4NS/Fox_Badger.rar":  "https://btafile.com/qj4ohm7nm4ns",
		"https://s131.btafile.com:183/d/qj4ohm7nm4ns/Fox.rar": "",
		"https://btafile.com/?op=registration":                "",
		"https://btafile.com/qj4ohm7nm4n":                     "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page sizes the file in brackets after its name in the heading.
func TestBtaFilesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}

// The second form shows the script's own captcha, digits the client reads
// off the page without asking anyone.
func TestTheDigitsOfTheSecondFormAreTypedWithoutAPrompt(t *testing.T) {
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("qj4ohm7nm4ns", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)})
	srv.Captcha(xfstest.Plain)
	srv.Countdown(45)
	c := xfs.NewClient(Site, srv.URL, srv.Client())
	ctx := context.Background()

	p, err := c.Open(ctx, c.NewSession(), link)
	if err != nil {
		t.Fatalf("Open = %v", err)
	}
	if p, err = p.Send(ctx, xfs.Input{}); err != nil {
		t.Fatalf("the free form answered %v", err)
	}
	if p.Captcha != nil || p.Countdown.Seconds() != 45 {
		t.Fatalf("the second form asks %+v and counts down %s, want no prompt and 45s", p.Captcha, p.Countdown)
	}
	if p, err = p.Send(ctx, xfs.Input{}); err != nil || p.Direct != srv.URL+"/d/qj4ohm7nm4ns/a.bin" {
		t.Errorf("the second form answered %+v, %v; want the link", p, err)
	}
}
