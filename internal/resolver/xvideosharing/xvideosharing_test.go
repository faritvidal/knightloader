package xvideosharing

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
		"https://xvideosharing.com/k3m9x2p7q1ab":     "https://xvideosharing.com/k3m9x2p7q1ab",
		"https://xvideosharing.com/?op=registration": "",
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
		Link:   "https://xvideosharing.com/k3m9x2p7q1ab",
		Gone:   "https://xvideosharing.com/g0n3g0n3g0n3",
		Name:   "k3m9x2p7q1ab.mp4",
		URL:    "https://d.xvideosharing.com/hls2/01/00000/k3m9x2p7q1ab_,l,n,.urlset/master.m3u8?t=DlbgH-L8QvITaFqM0Sh1c8Y9aG7GUyvo9ohVOKj7vGI&s=1797378501&e=43200&v=1518&i=0.3&sp=2000",
		HLS:    true,
	})
}
