package mediacm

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
		"https://cloudvideo.tv/k3m9x2p7q1ab": "https://media.cm/k3m9x2p7q1ab",
		"https://media.cm/k3m9x2p7q1ab":      "https://media.cm/k3m9x2p7q1ab",
		"https://media.cm/?op=registration":  "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestTheVideoIsReadFromItsPage(t *testing.T) {
	pages, err := fs.Sub(testdata, "testdata")
	if err != nil {
		t.Fatal(err)
	}
	xfstest.CheckMedia(t, xfstest.Media{
		Site:   Site,
		Pages:  pages,
		Routes: map[string]string{"/k3m9x2p7q1ab": "file.html", "/g0n3g0n3g0n3": "gone.html"},
		Link:   "https://cloudvideo.tv/k3m9x2p7q1ab",
		Gone:   "https://media.cm/g0n3g0n3g0n3",
		Name:   "Fantastic Mr Fox 2009 720p.mkv",
		URL:    "https://v3144.media.cm/v/01/00144/k3m9x2p7q1ab_o/o.mkv?t=aWAn4O0qtqOqTiKAWsn3IWawg4eknObt5v6S2N9OxKE&s=1797378470&e=21600&f=723582&sp=1000&i=0.0",
	})
}
