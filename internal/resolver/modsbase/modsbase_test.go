package modsbase

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"testing"
	"testing/fstest"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs/xfstest"
)

//go:embed testdata/*.html testdata/storage/*.html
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
		"https://modsbase.com/s33so6fhsmnf":                "https://modsbase.com/s33so6fhsmnf",
		"https://modsbase.com/s33so6fhsmnf/BMW.rar.html":   "https://modsbase.com/s33so6fhsmnf",
		"http://www.modsbase.com/S33SO6FHSMNF":             "https://modsbase.com/s33so6fhsmnf",
		"https://modsbase.com/report_file?id=s33so6fhsmnf": "",
		"https://modsbase.com/?op=registration":            "",
		"https://modsbase.com/s33so6fhsmn":                 "",
		"https://uploadfiles.eu/s33so6fhsmnf":              "https://modsbase.com/s33so6fhsmnf",
		"https://modsbasedl.com/s33so6fhsmnf":              "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page holds the free form with its countdown straight away.
func TestModsBasesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}

func TestTheLinkOnTheObjectStoreIsTheDownload(t *testing.T) {
	own := fstest.MapFS{}
	for _, name := range []string{"file.html", "gone.html"} {
		b, err := fs.ReadFile(pages(t), name)
		if err != nil {
			t.Fatal(err)
		}
		own[name] = &fstest.MapFile{Data: b}
	}
	b, err := fs.ReadFile(pages(t), "storage/link.html")
	if err != nil {
		t.Fatal(err)
	}
	own["link.html"] = &fstest.MapFile{Data: b}
	srv := xfstest.New(t, Site.Host, own)
	link := srv.Add("s33so6fhsmnf", xfstest.File{Name: "badger.rar", Body: make([]byte, 1024)})
	c := xfs.NewClient(Site, srv.URL, srv.Client())
	ctx := context.Background()

	p, err := c.Open(ctx, c.NewSession(), link)
	if err != nil {
		t.Fatal(err)
	}
	if p, err = p.Send(ctx, xfs.Input{}); err != nil {
		t.Fatal(err)
	}
	want := `https://modsbase.eu.obstorage.com/uploads/00214/s33so6fhsmnf?response-content-disposition=attachment%3B%20filename%3D%22badger.rar%22&X-Amz-Expires=3600`
	if p.Direct != want {
		t.Errorf("Direct = %q, want %q", p.Direct, want)
	}
}
