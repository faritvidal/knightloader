package vidhide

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
		"https://filelions.to/v/k3m9x2p7q1ab":      "https://vidhideplus.com/k3m9x2p7q1ab",
		"https://vidhideplus.com/k3m9x2p7q1ab":     "https://vidhideplus.com/k3m9x2p7q1ab",
		"https://vidhideplus.com/?op=registration": "",
		"https://vidhide.com/k3m9x2p7q1ab":         "https://vidhideplus.com/k3m9x2p7q1ab",
		"https://vidhidepro.com/k3m9x2p7q1ab":      "https://vidhideplus.com/k3m9x2p7q1ab",
		"https://vidhide.com/embed/k3m9x2p7q1ab":   "https://vidhideplus.com/k3m9x2p7q1ab",
		"https://callistanise.com/v/k3m9x2p7q1ab":  "https://vidhideplus.com/k3m9x2p7q1ab",
		"https://azipcdn.com/v/k3m9x2p7q1ab":       "",
		"https://vidhidepro.com/f/k3m9x2p7q1ab":    "https://vidhideplus.com/k3m9x2p7q1ab",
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
		Routes: map[string]string{"/embed/k3m9x2p7q1ab": "embed.html", "/embed/g0n3g0n3g0n3": "gone.html"},
		Link:   "https://filelions.to/v/k3m9x2p7q1ab",
		Gone:   "https://vidhideplus.com/g0n3g0n3g0n3",
		Name:   "k3m9x2p7q1ab.mp4",
		URL:    "https://m5QqjwpATPzb.acek-cdn.com/hls2/01/02280/k3m9x2p7q1ab_n/master.m3u8?t=LrxggO8GcXYf8agwkhQ0T-FIE68BgKH_muRKv1R4o7E&s=1797378434&e=129600&f=11403815&srv=7mpdXHbLdANq&i=0.4&sp=500&p1=7mpdXHbLdANq&p2=7mpdXHbLdANq&asn=0",
		HLS:    true,
	})
}
