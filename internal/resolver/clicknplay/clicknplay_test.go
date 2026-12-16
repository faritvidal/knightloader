package clicknplay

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
		"https://clicknplay.to/k3m9x2p7q1ab":     "https://clicknplay.to/k3m9x2p7q1ab",
		"https://clicknplay.to/?op=registration": "",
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
		Routes: map[string]string{"/embed-k3m9x2p7q1ab.html": "embed.html", "/embed-g0n3g0n3g0n3.html": "gone.html"},
		Link:   "https://clicknplay.to/k3m9x2p7q1ab",
		Gone:   "https://clicknplay.to/g0n3g0n3g0n3",
		Name:   "k3m9x2p7q1ab.mp4",
		URL:    "https://playtwo.clicknplay.to/d/iskozui7jitfpr27d4lb4giil5t7vxyfqk4gmu5tmx4mehtjyab4z5l73i4qkrtsuppasc4s/video.mp4",
	})
}
