package abstream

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
		"https://abstream.to/k3m9x2p7q1ab":     "https://abstream.to/k3m9x2p7q1ab",
		"https://abstream.to/?op=registration": "",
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
		Link:   "https://abstream.to/k3m9x2p7q1ab",
		Gone:   "https://abstream.to/g0n3g0n3g0n3",
		Name:   "Fantastic Mr Fox (2009).mp4",
		URL:    "https://happyams1.streambucket.xyz/hls2/01/00193/,k3m9x2p7q1ab_n,.urlset/master.m3u8?t=ie415a2ZPvB0qXE61Ck8lXtd-nzr-H7XJrsK8oW_lQA&s=1797378441&e=7200&v=75608443&srv=mystor1&i=0.3&sp=1000",
		HLS:    true,
	})
}
