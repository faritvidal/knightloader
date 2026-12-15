package xfstest

import (
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Media is a video or image host's site with its own pages, saved from the
// site, that its checks run on.
type Media struct {
	Site *xfs.Site
	// Pages hold the saved pages.
	Pages fs.FS
	// Routes name the saved page each request answers with, by its path and
	// query, or by "POST " and the path for a form sent there.
	Routes map[string]string
	// Link leads to a live video or picture, Gone to a deleted one.
	Link, Gone string
	// Name, URL and HLS are what reading Link has to find: the file's name
	// on its page, the address of the file or stream at the end and whether
	// that is a stream.
	Name, URL string
	HLS       bool
}

// CheckMedia runs the checks every video and image host has to pass on its
// own pages: the link check, and the walk from the link to the file or
// stream through every form on the way.
func CheckMedia(t *testing.T, m Media) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.RequestURI()
		if r.Method == http.MethodPost {
			key = "POST " + r.URL.Path
		}
		name, ok := m.Routes[key]
		if !ok {
			http.NotFound(w, r)
			return
		}
		body, err := fs.ReadFile(m.Pages, name)
		if err != nil {
			t.Errorf("saved page %s: %v", name, err)
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	c := xfs.NewClient(m.Site, srv.URL, srv.Client())

	t.Run("link check", func(t *testing.T) {
		pause := xfs.InspectPause
		xfs.InspectPause = 0
		t.Cleanup(func() { xfs.InspectPause = pause })
		r := xfs.Resolver{Site: m.Site, Client: c}

		got := r.Inspect(context.Background(), []string{m.Link, m.Gone})
		want := []resolver.LinkInfo{{Availability: core.AvailOnline, Name: m.Name}, {Availability: core.AvailOffline}}
		if !slices.Equal(got, want) {
			t.Errorf("Inspect = %+v\nwant      %+v", got, want)
		}
	})

	t.Run("download", func(t *testing.T) {
		ctx := context.Background()
		p, err := c.Open(ctx, c.NewSession(), m.Link)
		if err == nil && p.Name != m.Name {
			t.Errorf("named %q, want %q", p.Name, m.Name)
		}
		for step := 0; err == nil && p.Direct == "" && step < 5; step++ {
			p, err = p.Send(ctx, xfs.Input{})
		}
		switch {
		case err != nil:
			t.Fatalf("reading %s failed: %v", m.Link, err)
		case p.Direct != m.URL:
			t.Fatalf("read %q, want %q", p.Direct, m.URL)
		}
		if hls := p.Stream != nil && p.Stream.HLS; hls != m.HLS {
			t.Errorf("stream %v, want %v", hls, m.HLS)
		}
	})
}
