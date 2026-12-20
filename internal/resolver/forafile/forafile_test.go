package forafile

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
		"https://forafile.com/ff5k8jyfy725":                                     "https://forafile.com/ff5k8jyfy725",
		"https://forafile.com/ff5k8jyfy725/House.of.the.Dragon.S02E04.mp4.html": "https://forafile.com/ff5k8jyfy725",
		"http://www.forafile.com/FF5K8JYFY725":                                  "https://forafile.com/ff5k8jyfy725",
		"https://fs1.sfile.sbs/files/7/rm01kis8ck00jq/House.mp4":                "",
		"https://forafile.com/?op=registration":                                 "",
		"https://forafile.com/ff5k8jyfy72":                                      "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The file page holds the second form straight away, with the name in the
// heading, the size after "Filesize:" and an advert where the link would be.
// A deleted file answers 404 with the same form left empty.
func TestForafilesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: 404, TrafficLeft: 20480 << 20})
}
