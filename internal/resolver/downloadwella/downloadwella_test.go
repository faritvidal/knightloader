package downloadwella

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
		"https://downloadwella.com/alteqcav1c5j":                  "https://downloadwella.com/alteqcav1c5j",
		"https://downloadwella.com/alteqcav1c5j/Between.mkv.html": "https://downloadwella.com/alteqcav1c5j",
		"http://www.downloadwella.com/ALTEQCAV1C5J":               "https://downloadwella.com/alteqcav1c5j",
		"https://downloadwella.com/?op=registration":              "",
		"https://downloadwella.com/alteqcav1c5":                   "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page holds the second form straight away and writes the size in
// a panel beside the name.
func TestDownloadWellasOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound, TrafficLeft: 20480 << 20})
}
