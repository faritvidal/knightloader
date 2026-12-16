package lulustream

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
		"https://lulustream.com/k3m9x2p7q1ab":               "https://lulustream.com/k3m9x2p7q1ab",
		"https://lulu0.ovh/e/k3m9x2p7q1ab":                  "https://lulustream.com/k3m9x2p7q1ab",
		"https://luluvdo.com/d/K3M9X2P7Q1AB":                "https://lulustream.com/k3m9x2p7q1ab",
		"https://www.lulu.st/embed-k3m9x2p7q1ab.html":       "https://lulustream.com/k3m9x2p7q1ab",
		"https://luplaylu.com/k3m9x2p7q1ab/Fox.mp4.html":    "https://lulustream.com/k3m9x2p7q1ab",
		"https://lulustream.com/?op=registration":           "",
		"https://tnmr.org/hls2/02/k3m9x2p7q1ab/master.m3u8": "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestThePackedPlayersStreamIsReadUnderThePagesTitle(t *testing.T) {
	pages, err := fs.Sub(testdata, "testdata")
	if err != nil {
		t.Fatal(err)
	}
	xfstest.CheckMedia(t, xfstest.Media{
		Site:   Site,
		Pages:  pages,
		Routes: map[string]string{"/k3m9x2p7q1ab": "file.html", "/g0n3g0n3g0n3": "gone.html"},
		Link:   "https://lulu0.ovh/e/k3m9x2p7q1ab",
		Gone:   "https://lulustream.com/g0n3g0n3g0n3",
		Name:   "Fantastic Mr Fox (2009).mp4",
		URL:    "https://qke2xixz1pmbr.tnmr.org/hls2/02/02612/k3m9x2p7q1ab_h/master.m3u8?t=pEIjSoUhSYsWacgAKxFpf5j6JMgYVNZkCoNiN-OP06A&s=1797371305&e=28800&f=13061689&i=0.3&sp=0",
		HLS:    true,
	})
}
