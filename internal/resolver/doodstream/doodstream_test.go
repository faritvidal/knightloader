package doodstream

import (
	"embed"
	"io/fs"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs/xfstest"
)

//go:embed testdata/*
var testdata embed.FS

func TestEveryDomainAndLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"https://doodstream.com/e/k3m9x2p7q1ab": "https://doodstream.com/k3m9x2p7q1ab",
		"https://dood.re/d/K3M9X2P7Q1AB":        "https://doodstream.com/k3m9x2p7q1ab",
		"https://www.dood.to/e/k3m9x2p7q1ab":    "https://doodstream.com/k3m9x2p7q1ab",
		"https://my3cloud.com/e/k3m9x2p7q1ab":   "https://doodstream.com/k3m9x2p7q1ab",
		"https://myvidplay.com/e/k3m9x2p7q1ab":  "https://doodstream.com/k3m9x2p7q1ab",
		"https://dood.cx/e/k3m9x2p7q1ab":        "https://doodstream.com/k3m9x2p7q1ab",
		"https://doodstream.com/?op=register":   "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestThePlayersFileIsAskedForWithThePagesToken(t *testing.T) {
	stop := time.UnixMilli(1797378657000)
	now = func() time.Time { return stop }
	t.Cleanup(func() { now = time.Now })
	pages, err := fs.Sub(testdata, "testdata")
	if err != nil {
		t.Fatal(err)
	}
	xfstest.CheckMedia(t, xfstest.Media{
		Site:  Site,
		Pages: pages,
		Routes: map[string]string{
			"/e/k3m9x2p7q1ab": "embed.html",
			"/pass_md5/52554859-10-0-1797378657-f376f3a3ccd2aa550ec5d8f9ae573648/t0k3nt0k3nt0k3nt0k3nabcd": "pass.txt",
			"/e/g0n3g0n3g0n3": "gone.html",
		},
		Link: "https://dood.re/d/k3m9x2p7q1ab",
		Gone: "https://doodstream.com/e/g0n3g0n3g0n3",
		Name: "VID 20220319 161659.mp4",
		URL:  "https://k1048ns.cloudatacdn.com/u5kjwfucfhg3sdgge4fuuii2igtn4rkqatezb5f6c452ofxtydcdp6u5mtka/k9r16zx5c5~t0k3nt0k3n?token=t0k3nt0k3nt0k3nt0k3nabcd&expiry=1797378657000",
	})
}
