package kenfiles

import (
	"embed"
	"io/fs"
	"net/http"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs/xfstest"
)

//go:embed testdata/*.html
var testdata embed.FS

func pages(t *testing.T) fs.FS {
	sub, err := fs.Sub(testdata, "testdata")
	if err != nil {
		t.Fatal(err)
	}
	return sub
}

func TestEveryDomainAndLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"https://kenfiles.com/w9sjhkofn5u1":            "https://kenfiles.com/w9sjhkofn5u1",
		"https://kenfiles.com/w9sjhkofn5u1.html":       "https://kenfiles.com/w9sjhkofn5u1",
		"http://www.kenfiles.com/W9SJHKOFN5U1/fox.rar": "https://kenfiles.com/w9sjhkofn5u1",
		"https://kenfiles.com/login":                   "",
		"https://kfs.space/w9sjhkofn5u1":               "",
		"https://kenfiles.com/w9sjhkofn5u":             "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The waiting period the file page shows is sat out once, on the second
// form's countdown.
func TestKenFilesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}
