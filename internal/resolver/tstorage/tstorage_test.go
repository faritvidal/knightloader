package tstorage

import (
	"embed"
	"io/fs"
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
		"https://tstorage.info/74emm0aectt5":               "https://tstorage.info/74emm0aectt5",
		"https://tstorage.info/74emm0aectt5.html":          "https://tstorage.info/74emm0aectt5",
		"http://www.tstorage.info/74EMM0AECTT5/fox.zip":    "https://tstorage.info/74emm0aectt5",
		"https://tstorage.info:183/d/74emm0aectt5/fox.zip": "",
		"https://tstorage.info/catalogue/":                 "",
		"https://tstorage.info/74emm0aectt":                "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page holds the second form straight away and cuts a long name
// short, so the name and the size in bytes come from the code for forums.
func TestTStoragesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}
