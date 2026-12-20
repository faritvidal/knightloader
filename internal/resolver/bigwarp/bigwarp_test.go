package bigwarp

import (
	"embed"
	"io/fs"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs/xfstest"
)

//go:embed testdata/*.html
var testdata embed.FS

func TestEveryDomainAndLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"https://bigwarp.pro/k3m9x2p7q1ab":              "https://bigwarp.pro/k3m9x2p7q1ab",
		"https://bigwarp.io/k3m9x2p7q1ab":               "https://bigwarp.pro/k3m9x2p7q1ab",
		"https://bigwarp.art/embed-k3m9x2p7q1ab.html":   "https://bigwarp.pro/k3m9x2p7q1ab",
		"https://www.bigwarp.cc/d/K3M9X2P7Q1AB":         "https://bigwarp.pro/k3m9x2p7q1ab",
		"https://bigwarp.pro/k3m9x2p7q1ab/Fox.mp4.html": "https://bigwarp.pro/k3m9x2p7q1ab",
		"https://bigwarp.pro/?op=registration":          "",
		"https://bigwarp.pro/k3m9x2p7q1a":               "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// BigWarp answers a code it does not know with the page of another video.
func TestTheBestQualityComesThroughTheVideoDownload(t *testing.T) {
	pages, err := fs.Sub(testdata, "testdata")
	if err != nil {
		t.Fatal(err)
	}
	xfstest.CheckMedia(t, xfstest.Media{
		Site:  Site,
		Pages: pages,
		Routes: map[string]string{
			"/k3m9x2p7q1ab":          "file.html",
			"/d/k3m9x2p7q1ab_x":      "download.html",
			"POST /d/k3m9x2p7q1ab_x": "link.html",
			"/g0n3g0n3g0n3":          "other.html",
		},
		Link: "https://bigwarp.pro/k3m9x2p7q1ab",
		Gone: "https://bigwarp.pro/g0n3g0n3g0n3",
		Name: "Fantastic Mr Fox (2009).mp4",
		URL:  "https://fs39.bigwarp.io/v/01/01229/k3m9x2p7q1ab_x/Fantastic_Mr_Fox_2009.mp4?t=HFDBD2ohb32a6GD2a5ju8MmODyU5DQ&s=1797371231&e=43200&f=6147515&sp=300&i=0.0",
	})
}
