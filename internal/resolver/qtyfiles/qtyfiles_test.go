package qtyfiles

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
		"https://qtyfiles.com/yoef799h2b4e":                 "https://qtyfiles.com/yoef799h2b4e",
		"https://qtyfiles.com/yoef799h2b4e/nearme.rar.html": "https://qtyfiles.com/yoef799h2b4e",
		"http://www.qtyfiles.com/YOEF799H2B4E":              "https://qtyfiles.com/yoef799h2b4e",
		"https://qtyfiles.com/register.html":                "",
		"https://qtyfiles.com/yoef799h2b4":                  "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page writes the name in a heading of its own and the size after
// "file size -".
func TestQtyFilesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}
