package ytdlp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/testenv"
)

// A Vidara link on one of its passing domains, and the stream behind it with
// the token cut.
const (
	vidaraLink   = "http://mirror.example/e/n5LUZ1bQNE0G"
	vidaraCode   = "n5LUZ1bQNE0G"
	vidaraMaster = "https://s11.example/hls/token/master.m3u8?token=x"
)

// fakeVidara answers like a Vidara domain. page replaces the player page.
type fakeVidara struct {
	stream   string
	page     string
	apiGone  bool
	requests []string
	sent     struct {
		Filecode string   `json:"filecode"`
		Device   string   `json:"device"`
		Codecs   []string `json:"codecs"`
	}
}

func (f *fakeVidara) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/e/"+vidaraCode:
		if f.page != "" {
			io.WriteString(w, f.page)
			return
		}
		io.WriteString(w, `<html><head><title>holiday 1</title></head><body><script>`+
			`var o={abouttext:"Vidara",aboutlink:"https://vidara.so/"}</script></body></html>`)
	case r.Method == http.MethodPost && r.URL.Path == "/api/stream":
		if f.apiGone {
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"error":"Video not found"}`)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&f.sent)
		io.WriteString(w, `{"filecode":"`+vidaraCode+`","streaming_url":"`+cmp.Or(f.stream, vidaraMaster)+`","title":""}`)
	default:
		http.NotFound(w, r)
	}
}

func vidaraSite(t *testing.T, f *fakeVidara) *http.Client {
	t.Helper()
	resolveNoHosts(t)
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	addr := srv.Listener.Addr().String()
	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		},
	}}
}

func TestAVidaraLinkBecomesItsStreamOnAnyDomain(t *testing.T) {
	for _, link := range []string{vidaraLink, "http://other.example/v/" + vidaraCode} {
		f := &fakeVidara{}
		s, ok, err := unwrap(context.Background(), vidaraSite(t, f), link)
		if !ok || err != nil {
			t.Fatalf("unwrap(%q) = ok %v, err %v; want the stream", link, ok, err)
		}
		if s.url != vidaraMaster || s.title != "holiday 1" || s.id != vidaraCode {
			t.Errorf("unwrap(%q) = %+v", link, s)
		}
		if want := link[:strings.Index(link, ".example")] + ".example/"; s.referer != want {
			t.Errorf("referer = %q, want %q", s.referer, want)
		}
		if f.sent.Filecode != vidaraCode || f.sent.Device != "web" || !slices.Equal(f.sent.Codecs, []string{"av1", "h265"}) {
			t.Errorf("the player API was asked %+v", f.sent)
		}
	}
}

func TestAVidaraVideoThatIsGoneSaysSo(t *testing.T) {
	_, ok, err := unwrap(context.Background(), vidaraSite(t, &fakeVidara{apiGone: true}), vidaraLink)
	if !ok || !errors.Is(err, errEmbedGone) {
		t.Errorf("unwrap = ok %v, err %v; want the video gone", ok, err)
	}
}

func TestAnotherSitesPlayerPageGoesToYtdlpAsItIs(t *testing.T) {
	f := &fakeVidara{page: `<html><title>x</title><script>fetch("/api/stream")</script></html>`}
	if _, ok, err := unwrap(context.Background(), vidaraSite(t, f), vidaraLink); ok || err != nil {
		t.Errorf("unwrap = ok %v, err %v; want the link left alone", ok, err)
	}
	if len(f.requests) != 1 {
		t.Errorf("requests = %q, want the page alone", f.requests)
	}
	if _, ok, err := unwrap(context.Background(), vidaraSite(t, &fakeVidara{}), "http://mirror.example/e/aaaaaaaaaaaa"); ok || err != nil {
		t.Errorf("a missing page: ok %v, err %v; want the link left alone", ok, err)
	}
}

func TestAPlayerOnTheInternetNamesNoStreamInTheHomeNetwork(t *testing.T) {
	f := &fakeVidara{stream: "http://192.168.1.1/reboot"}
	if _, ok, err := unwrap(t.Context(), vidaraSite(t, f), vidaraLink); !ok || !errors.Is(err, errEmbedInside) {
		t.Errorf("unwrap = ok %v, err %v; want the stream refused", ok, err)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAPlayerPageOnTheInternetIsNotFollowedIntoTheHomeNetwork(t *testing.T) {
	resolveNoHosts(t)
	asked := false
	inside := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked = true }))
	defer inside.Close()
	direct := httpx.New(httpx.Options{}).Transport
	c := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "videos.example" {
			return direct.RoundTrip(r)
		}
		return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": {inside.URL}}, Body: http.NoBody, Request: r}, nil
	})}
	if _, ok, err := unwrap(t.Context(), c, "https://videos.example/e/"+vidaraCode); ok || err != nil {
		t.Errorf("unwrap = ok %v, err %v; want the link left alone", ok, err)
	}
	if asked {
		t.Error("the redirect led to a server in the home network")
	}
}

func TestAPlayerWhoseHostHasAnAddressAtHomeLeadsNowhereInside(t *testing.T) {
	was := net.DefaultResolver
	t.Cleanup(func() { net.DefaultResolver = was })
	testenv.NoDNS()
	var asked atomic.Int32
	inside := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked.Add(1) }))
	defer inside.Close()
	direct := httpx.New(httpx.Options{}).Transport
	site := &fakeVidara{stream: "http://192.168.1.1/reboot"}
	for name, moved := range map[string]string{"page": "/e/" + vidaraCode, "API": "/api/stream", "stream": ""} {
		c := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != testenv.MixedName {
				return direct.RoundTrip(r)
			}
			w := httptest.NewRecorder()
			if r.URL.Path == moved {
				http.Redirect(w, r, inside.URL, http.StatusTemporaryRedirect)
			} else {
				site.ServeHTTP(w, r)
			}
			return w.Result(), nil
		})}
		_, _, err := unwrap(t.Context(), c, "http://"+testenv.MixedName+"/e/"+vidaraCode)
		if asked.Swap(0) != 0 {
			t.Errorf("the player's %s led to a server in the home network", name)
		}
		if name == "stream" && !errors.Is(err, errEmbedInside) {
			t.Errorf("err = %v, want the stream refused", err)
		}
	}
}
