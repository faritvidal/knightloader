package ytdlp

import (
	"context"
	"io"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

const wayProxy, waySockets = "http://user:secret@127.0.0.1:9", "socks5h://user:other@127.0.0.1:8"

// recordedWay has b go through a way that names wayProxy, and notes the limit
// of each and how many are open.
func recordedWay(t *testing.T, b *Backend) (limits *[]httpx.Scope, open *atomic.Int32) {
	t.Helper()
	limits, open = new([]httpx.Scope), new(atomic.Int32)
	b.Way = func(limit httpx.Scope, sockets bool) (Way, error) {
		*limits = append(*limits, limit)
		open.Add(1)
		w := Way{Close: func() { open.Add(-1) }}
		w.Proxy, _ = url.Parse(wayProxy)
		if sockets {
			w.Sockets, _ = url.Parse(waySockets)
		}
		return w, nil
	}
	return limits, open
}

func TestARunIsToldItsProxyWhereNoOtherProgramReadsIt(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://proxy.example:3128")
	t.Setenv("no_proxy", "*")
	b := NewBackend("yt-dlp", t.TempDir(), nil)
	_, open := recordedWay(t, b)
	for link, sockets := range map[string]bool{
		"https://192.0.2.1/watch":                false,
		"https://live.fc2.com/12345/":            true,
		"https://live.nicovideo.jp/watch/lv1234": true,
	} {
		cmd, done, err := b.command(httpx.Confine(t.Context(), httpx.ScopePublic), nil, link)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.Join(cmd.Args, " "), "secret") {
			t.Errorf("%s: the password is among the arguments %q", link, cmd.Args)
		}
		var proxies []string
		for _, e := range cmd.Env {
			if name, _, _ := strings.Cut(strings.ToLower(e), "="); strings.HasSuffix(name, "_proxy") {
				proxies = append(proxies, e)
			}
		}
		if sockets {
			want := []string{"http_proxy=" + wayProxy, "https_proxy=" + wayProxy, "all_proxy=" + wayProxy, "ws_proxy=" + waySockets, "wss_proxy=" + waySockets}
			if !slices.Equal(proxies, want) || cmd.Stdin != nil {
				t.Errorf("%s: the environment names %q and the input is %v", link, proxies, cmd.Stdin)
			}
		} else {
			conf, err := io.ReadAll(cmd.Stdin)
			if want := `--proxy "` + wayProxy + `"` + "\n"; err != nil || string(conf) != want {
				t.Errorf("yt-dlp is told %q on its input (%v), want %q", conf, err, want)
			}
			if got, _ := valueAfter(cmd.Args, "--config-locations"); got != "-" {
				t.Errorf("yt-dlp is not told to read its input: %q", cmd.Args)
			}
			if len(proxies) > 0 {
				t.Errorf("the environment still names %q", proxies)
			}
		}
		done()
	}
	if n := open.Load(); n != 0 {
		t.Errorf("%d ways are still open", n)
	}
}

func TestARunReachesNoFurtherInThanItsLinkAndItsContext(t *testing.T) {
	b := NewBackend("yt-dlp", t.TempDir(), nil)
	limits, _ := recordedWay(t, b)
	public := httpx.Confine(t.Context(), httpx.ScopePublic)
	for _, c := range []struct {
		ctx  context.Context
		link string
		want httpx.Scope
	}{
		{t.Context(), "https://192.0.2.1/v", httpx.ScopePublic},
		{t.Context(), "http://192.168.1.5/v", httpx.ScopeLocal},
		{public, "http://192.168.1.5/v", httpx.ScopePublic},
	} {
		cmd, _, err := b.command(c.ctx, nil, c.link)
		if err != nil {
			t.Fatal(err)
		}
		if got := (*limits)[len(*limits)-1]; got != c.want {
			t.Errorf("%s got the limit %d, want %d", c.link, got, c.want)
		}
		if got := hasArg(cmd.Args, "--downloader-args"); got != (c.want == httpx.ScopePublic) {
			t.Errorf("%s: ffmpeg kept to the web is %v", c.link, got)
		}
	}
}

func TestAProbeGoesThroughAWayAndEndsIt(t *testing.T) {
	b := fakeYtdlpBackend(t, "proxy")
	limits, open := recordedWay(t, b)
	got, err := b.ProbeTitle(t.Context(), "http://192.168.1.5/v", nil)
	if err != nil || got.Title != wayProxy {
		t.Errorf("the probe went through %q, %v", got.Title, err)
	}
	if len(*limits) != 1 {
		t.Errorf("%d ways were made, want one", len(*limits))
	}
	for deadline := time.Now().Add(5 * time.Second); open.Load() != 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the way is still open after the probe")
		}
	}
}
