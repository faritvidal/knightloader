package onevid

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
		"https://1vid.xyz/k3m9x2p7q1ab":     "https://1vid.xyz/k3m9x2p7q1ab",
		"https://1vid.xyz/?op=registration": "",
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
		Link:   "https://1vid.xyz/k3m9x2p7q1ab",
		Gone:   "https://1vid.xyz/g0n3g0n3g0n3",
		Name:   "k3m9x2p7q1ab.mp4",
		URL:    "https://proxydwxro3640gfvbnssxdffdvwerwe432vxcvxcvbcx321scvx5cdsw1sfsd.1vid.online/hls2/01/00019/k3m9x2p7q1ab_n/master.m3u8?t=JLY6eLCkVwKxoZCMNML_nSS4ZrcZdNhsnZfBJ1ai--s&s=1797378481&e=7200&f=95153&srv=server25v9xvfrenghnmitgfbx&i=0.0&sp=2048&p1=proxydwxro3640gfvbnssxdffdvwerwe432vxcvxcvbcx321scvx5cdsw1sfsd&p2=proxydwxro3640gfvbnssxdffdvwerwe432vxcvxcvbcx321scvx5cdsw1sfsd",
		HLS:    true,
	})
}
