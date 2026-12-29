package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ytdlp"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// An archive's item page holds its videos as files with a height and no
// codec.
const archiveItem = "https://videos.example/details/BigBuckBunny_124"

var archiveFormats = []ytdlp.FormatEntry{
	{FormatID: "ogv", Ext: "ogv", Width: 533, Height: 300},
	{FormatID: "mp4", Ext: "mp4", Width: 640, Height: 360},
}

// ytdlpLeaving is an app whose yt-dlp leaves host to a hoster client, as it
// does with every file hoster, and whose stand-in client takes the host.
func ytdlpLeaving(t *testing.T, host string) *App {
	t.Helper()
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	fake, _ := newFakeYtdlp()
	fake.title = "Big Buck Bunny"
	fake.formats = archiveFormats
	wireYtdlp(a, fake)
	a.Registry.Register(ytdlp.Resolver{Leave: func(h string) bool { return h == host }})
	a.Registry.Register(fakeResolver{id: "hosterclient", prio: 10, host: host})
	return a
}

func TestAPinnedProbeAsksYtdlpAboutAHostItLeaves(t *testing.T) {
	a := ytdlpLeaving(t, "videos.example")
	if _, err := a.LinkQualities(context.Background(), archiveItem, false, false, false); !errors.Is(err, ErrNotAMediaLink) {
		t.Errorf("unpinned, the probe answers %v, want ErrNotAMediaLink", err)
	}
	menus, err := a.LinkQualities(context.Background(), archiveItem, true, false, false)
	if err != nil {
		t.Fatalf("pinned, the probe answers %v", err)
	}
	if len(menus.VideoTracks) == 0 || len(menus.Qualities) == 0 {
		t.Errorf("pinned, the probe offers tracks %v and qualities %v, want the item's videos", menus.VideoTracks, menus.Qualities)
	}
}

// fetchingProber asks for the page itself, by the way a yt-dlp under ctx takes.
type fetchingProber struct {
	fakeYtdlpBackend
	a *App
}

func (p fetchingProber) ProbeTitle(ctx context.Context, link string, sent map[string]string) (ytdlp.ProbeResult, error) {
	limit, _ := httpx.Confinement(httpx.Confine(ctx, httpx.ScopeLocal))
	way, err := p.a.ytdlpWay(limit, false)
	if err != nil {
		return ytdlp.ProbeResult{}, err
	}
	defer way.Close()
	c := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(way.Proxy)}}
	resp, err := c.Get(link)
	if err != nil {
		return ytdlp.ProbeResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ytdlp.ProbeResult{}, errors.New(resp.Status)
	}
	return p.fakeYtdlpBackend.ProbeTitle(ctx, link, sent)
}

// The extension's button asks about every page that shows a video, and nobody
// clicked on anything for that.
func TestAPinnedProbeStaysOutOfTheHomeNetwork(t *testing.T) {
	a := ytdlpLeaving(t, "videos.example")
	fake, _ := newFakeYtdlp()
	fake.formats = archiveFormats
	var asked atomic.Int32
	home := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked.Add(1) }))
	defer home.Close()
	for _, link := range []string{home.URL + "/details/a", strings.Replace(home.URL, "127.0.0.1", "localhost", 1) + "/details/a"} {
		if _, err := a.linkProbe(t.Context(), fetchingProber{fake, a}, link, nil, false, true); err == nil || asked.Load() != 0 {
			t.Errorf("the button's probe of %s answered %v and reached the server %d times, want a refusal", link, err, asked.Load())
		}
	}
	if _, err := a.linkProbe(t.Context(), fetchingProber{fake, a}, home.URL+"/details/a", nil, false, false); err != nil || asked.Load() != 1 {
		t.Errorf("a link added on purpose answered %v and reached the server %d times, want its menus", err, asked.Load())
	}
}

func TestAnAnswerForTheButtonServesTheLinkAddedAfterIt(t *testing.T) {
	a := ytdlpLeaving(t, "videos.example")
	p := &signInProber{}
	for _, public := range []bool{true, false} {
		if _, err := a.linkProbe(t.Context(), p, archiveItem, nil, false, public); err != nil {
			t.Fatal(err)
		}
	}
	if len(p.seen) != 1 {
		t.Errorf("the video was asked about %d times, want once", len(p.seen))
	}
}

func TestALinkPinnedToYtdlpStagesEveryRowThereWhileAPasteKeepsItsRouting(t *testing.T) {
	a := ytdlpLeaving(t, "videos.example")

	pasted := a.AddLinks([]string{"https://videos.example/details/another_item"}, "")
	if len(pasted) != 1 || pasted[0].Resolver != "hosterclient" || pasted[0].ResolverPin != "" {
		t.Fatalf("a pasted videos.example link staged as %+v, want one unpinned row on the hoster client", pasted)
	}

	choice := &ytdlp.LinkChoice{Variants: []ytdlp.Variant{ytdlp.VariantVideo, ytdlp.VariantDescription}}
	if _, err := a.AddLinkBatch([]string{archiveItem}, "", OriginCnL, LinkBatchOptions{Choice: choice, Resolver: "ytdlp"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the pinned link's rows", func() bool { return len(tasksSharingURL(a, archiveItem)) > 1 })
	for _, row := range tasksSharingURL(a, archiveItem) {
		if row.Resolver != "ytdlp" || row.ResolverPin != "ytdlp" {
			t.Errorf("row %s is on %q pinned to %q, want ytdlp for each", row.Variant, row.Resolver, row.ResolverPin)
		}
	}
}

func TestATaskPinnedToYtdlpGoesThereOnAHostItLeaves(t *testing.T) {
	a := ytdlpLeaving(t, "videos.example")

	if got := resolverIDOf(a.resolverForTaskLocked(&core.Task{URL: archiveItem})); got != "hosterclient" {
		t.Errorf("an unpinned videos.example link goes to %q, want the hoster client", got)
	}
	if got := resolverIDOf(a.resolverForTaskLocked(&core.Task{URL: archiveItem, ResolverPin: "ytdlp"})); got != "ytdlp" {
		t.Errorf("a videos.example link pinned to ytdlp goes to %q, want ytdlp", got)
	}
}

func TestABatchWithAPinItCannotHaveIsRefused(t *testing.T) {
	a := ytdlpLeaving(t, "videos.example")
	for name, opts := range map[string]LinkBatchOptions{
		"an unknown backend":      {Resolver: "nosuch"},
		"a file from the browser": {Resolver: "ytdlp", File: true},
	} {
		if _, err := a.AddLinkBatch([]string{archiveItem}, "", OriginCnL, opts); err == nil {
			t.Errorf("%s: the batch was staged, want it refused", name)
		}
	}
	if n := len(a.Tasks()); n != 0 {
		t.Errorf("%d tasks were staged for refused batches", n)
	}
}
