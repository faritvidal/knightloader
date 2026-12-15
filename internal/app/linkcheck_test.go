package app

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/jd"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// nativeClient is a client of KnightLoader's own for native.example, which
// answers what is behind its links from a fixed table.
type nativeClient struct {
	infos map[string]resolver.LinkInfo

	mu    sync.Mutex
	asked []string
}

func (*nativeClient) Info() resolver.Info { return resolver.Info{ID: "nativetest", Prio: 42} }

func (*nativeClient) Match(raw string) bool { return strings.Contains(raw, "native.example") }

func (*nativeClient) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	return resolver.Result{DirectURL: req.URL, Name: req.URL}, nil
}

func (*nativeClient) Domains() []string { return []string{"native.example"} }

func (c *nativeClient) Inspect(_ context.Context, urls []string) []resolver.LinkInfo {
	c.mu.Lock()
	c.asked = append(c.asked, urls...)
	c.mu.Unlock()
	out := make([]resolver.LinkInfo, len(urls))
	for i, u := range urls {
		out[i] = c.infos[u]
	}
	return out
}

// checkingService is a debrid service that takes native.example and
// batch.example links and checks them from a fixed table.
type checkingService struct {
	verdicts map[string]core.Availability

	mu    sync.Mutex
	asked []string
}

func (*checkingService) Info() resolver.Info { return resolver.Info{ID: "servicetest", Prio: 45} }

func (*checkingService) Match(raw string) bool {
	return strings.Contains(raw, "native.example") || strings.Contains(raw, "batch.example")
}

func (*checkingService) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	return resolver.Result{DirectURL: req.URL, Name: req.URL}, nil
}

func (s *checkingService) Check(_ context.Context, urls []string) ([]core.Availability, error) {
	s.mu.Lock()
	s.asked = append(s.asked, urls...)
	s.mu.Unlock()
	out := make([]core.Availability, len(urls))
	for i, u := range urls {
		out[i] = s.verdicts[u]
	}
	return out, nil
}

func collectedHosterLink(t *testing.T, a *App, url string, mode core.DownloadMode) string {
	t.Helper()
	return putTask(t, a, core.Task{URL: url, Name: url, Status: core.StatusCollected, Enabled: true, Mode: mode}).ID
}

// A link a debrid service would fetch is still checked by the hoster's own
// client, which asks the hoster itself and spends no service quota.
func TestTheOwnClientChecksALinkADebridServiceWouldFetch(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const link = "https://native.example/f/gone"
	native := &nativeClient{infos: map[string]resolver.LinkInfo{link: {Availability: core.AvailOffline}}}
	svc := &checkingService{verdicts: map[string]core.Availability{link: core.AvailOnline}}
	a.Registry.Register(native)
	a.Registry.Register(svc)
	id := collectedHosterLink(t, a, link, core.ModePremium)

	a.RecheckTasks([]string{id})

	if live := snapshot(t, a, id); live.Resolver != "servicetest" || live.Online != core.AvailOffline {
		t.Errorf("routed to %q and read %q, want the service's link read offline as its own client says", live.Resolver, live.Online)
	}
	if len(svc.asked) != 0 {
		t.Errorf("the service was asked about %v as well", svc.asked)
	}
}

// When JD would fetch a link, a debrid service that takes it too says whether
// it is there, and JD is not asked.
func TestADebridServiceChecksALinkJDWouldFetch(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const link = "https://batch.example/file/abc"
	svc := &checkingService{verdicts: map[string]core.Availability{link: core.AvailOffline}}
	a.Registry.Register(svc)
	a.Registry.Register(jd.Resolver{})
	stub := &stubInspector{answers: map[string]jd.LinkInfo{link: {Availability: core.AvailOnline, Name: "movie.mkv"}}}
	useJD(a, stub)
	if _, err := a.SaveResolverOrder([]string{"jd", "servicetest"}); err != nil {
		t.Fatal(err)
	}
	id := collectedHosterLink(t, a, link, core.ModeFree)

	a.RecheckTasks([]string{id})

	live := snapshot(t, a, id)
	if live.Resolver != "jd" {
		t.Fatalf("routed to %q, want jd", live.Resolver)
	}
	if live.Online != core.AvailOffline || !strings.Contains(live.Error, "servicetest") {
		t.Errorf("read %q (%q), want offline on the service's word", live.Online, live.Error)
	}
	if slices.Contains(stub.asked, link) {
		t.Error("JD was asked about a link the service had answered for")
	}
}

// JD comes last: it answers only for a link nothing before it could judge.
func TestJDAnswersOnlyWhatNothingElseCould(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	const known, shy = "https://batch.example/file/known", "https://batch.example/file/shy"
	svc := &checkingService{verdicts: map[string]core.Availability{known: core.AvailOnline, shy: core.AvailUncheckable}}
	a.Registry.Register(svc)
	stub := &stubInspector{answers: map[string]jd.LinkInfo{
		known: {Availability: core.AvailOffline},
		shy:   {Availability: core.AvailOffline},
	}}
	useJD(a, stub)
	knownID, shyID := collectedHosterLink(t, a, known, core.ModeFree), collectedHosterLink(t, a, shy, core.ModeFree)

	a.RecheckTasks(nil)

	if live := snapshot(t, a, knownID); live.Online != core.AvailOnline {
		t.Errorf("the link the service found reads %q, want online", live.Online)
	}
	if live := snapshot(t, a, shyID); live.Online != core.AvailOffline || !strings.Contains(live.Error, "jd") {
		t.Errorf("the link the service could not judge reads %q (%q), want JD's offline", live.Online, live.Error)
	}
	if !slices.Equal(stub.asked, []string{shy}) {
		t.Errorf("JD was asked about %v, want only the link the service could not judge", stub.asked)
	}
}

// With neither the hoster's own client, a debrid service nor JD to ask, a
// link reads neither online nor offline.
func TestALinkNobodyCanCheckReadsUncheckable(t *testing.T) {
	a, _ := newRuleApp(t, func(*settings.Settings, string) {})
	a.Registry.Register(jd.Resolver{})
	id := collectedHosterLink(t, a, "https://unknown-hoster.example/file/abc", core.ModeFree)

	a.RecheckTasks([]string{id})

	if live := snapshot(t, a, id); live.Online != core.AvailUncheckable {
		t.Errorf("read %q, want uncheckable", live.Online)
	}
}
