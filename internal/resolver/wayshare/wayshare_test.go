package wayshare

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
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
		"https://wayshare.cc/ie92qciohdzj":                                  "https://wayshare.cc/ie92qciohdzj",
		"https://wayshare.cc/ie92qciohdzj/0gn2r57zda93niw0yjv4s_source.mp4": "https://wayshare.cc/ie92qciohdzj",
		"http://www.wayshare.cc/IE92QCIOHDZJ.html":                          "https://wayshare.cc/ie92qciohdzj",
		"https://wayshare.cc/premium/":                                      "",
		"https://wayshare.cc/ie92qciohdz":                                   "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The pages name the file in the title of their heading and play a preview
// from a path the script's own download links use, which the link page
// shows beside the download button.
func TestWaySharesOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), TrafficLeft: 20480 << 20})
}

func TestAPremiumOnlyVideoIsNamedAndHeldForPremium(t *testing.T) {
	pause := xfs.InspectPause
	xfs.InspectPause = 0
	t.Cleanup(func() { xfs.InspectPause = pause })
	srv := xfstest.New(t, Site.Host, pages(t))
	link := srv.Add("ie92qciohdzj", xfstest.File{Name: "0gn2r57zda93niw0yjv4s_source.mp4", Body: make([]byte, 3<<20), PremiumOnly: true})
	c := xfs.NewClient(Site, srv.URL, srv.Client())

	r := xfs.Resolver{Site: Site, Client: c}
	want := []resolver.LinkInfo{{Availability: core.AvailOnline, Name: "0gn2r57zda93niw0yjv4s_source.mp4", Size: 3 << 20}}
	if got := r.Inspect(context.Background(), []string{link}); !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
	if _, err := c.Open(context.Background(), c.NewSession(), link); !errors.Is(err, xfs.ErrPremiumOnly) {
		t.Errorf("Open = %v, want the file held for premium", err)
	}
}
