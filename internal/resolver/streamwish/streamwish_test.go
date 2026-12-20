package streamwish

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
		"https://streamwish.to/e/k3m9x2p7q1ab":    "https://embedwish.com/k3m9x2p7q1ab",
		"https://embedwish.com/k3m9x2p7q1ab":      "https://embedwish.com/k3m9x2p7q1ab",
		"https://embedwish.com/?op=registration":  "",
		"https://streamwish.com/k3m9x2p7q1ab":     "https://embedwish.com/k3m9x2p7q1ab",
		"https://streamwish.to/k3m9x2p7q1ab":      "https://embedwish.com/k3m9x2p7q1ab",
		"https://hglink.to/e/K3M9X2P7Q1AB":        "https://embedwish.com/k3m9x2p7q1ab",
		"https://awish.pro/e/k3m9x2p7q1ab":        "https://embedwish.com/k3m9x2p7q1ab",
		"https://www.streamwish.com/k3m9x2p7q1ab": "https://embedwish.com/k3m9x2p7q1ab",
		"https://embedwish.com/f/k3m9x2p7q1ab":    "https://embedwish.com/k3m9x2p7q1ab",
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
		Routes: map[string]string{"/e/k3m9x2p7q1ab": "embed.html", "/e/g0n3g0n3g0n3": "gone.html"},
		Link:   "https://streamwish.to/e/k3m9x2p7q1ab",
		Gone:   "https://embedwish.com/g0n3g0n3g0n3",
		Name:   "Fantastic_Mr_Fox.mp4",
		URL:    "https://qCsH3mKRD1SG2.premilkyway.com/hls2/01/11241/k3m9x2p7q1ab_,l,n,.urlset/master.m3u8?t=zamdmdbexRvmaUFyPshbe2PnZgOuy03DQizzdIZw6v0&s=1797378430&e=129600&f=56208754&srv=rcw6bat4y3dx8&i=0.4&sp=500&p1=rcw6bat4y3dx8&p2=rcw6bat4y3dx8&asn=0",
		HLS:    true,
	})
}
