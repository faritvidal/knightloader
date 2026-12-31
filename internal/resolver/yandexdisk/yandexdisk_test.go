package yandexdisk

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/yandexdisk/ydtest"
)

func TestEveryDomainAndShareFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://disk.yandex.ru/d/ahNF6_YRiAkeZA":                    "https://disk.yandex.ru/d/ahNF6_YRiAkeZA",
		"https://disk.yandex.com/d/ahNF6_YRiAkeZA":                   "https://disk.yandex.ru/d/ahNF6_YRiAkeZA",
		"http://disk.yandex.net/d/ahNF6_YRiAkeZA/":                   "https://disk.yandex.ru/d/ahNF6_YRiAkeZA",
		"https://yadi.sk/d/ahNF6_YRiAkeZA?w=1":                       "https://disk.yandex.ru/d/ahNF6_YRiAkeZA",
		"https://yadi.sk/i/Xy-12_ab":                                 "https://disk.yandex.ru/i/Xy-12_ab",
		"https://disk.yandex.com/d/RJJgoQNFJlWO9Q/subfolder/a b.txt": "https://disk.yandex.ru/d/RJJgoQNFJlWO9Q/subfolder/a%20b.txt",
	} {
		got, ok := Normalize(raw)
		if !ok || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{
		"https://disk.yandex.ru/",
		"https://disk.yandex.ru/client/disk",
		"https://yandex.ru/d/ahNF6_YRiAkeZA",
		"https://example.com/d/ahNF6_YRiAkeZA",
	} {
		if (Resolver{}).Match(raw) {
			t.Errorf("Match(%q) = true", raw)
		}
	}
}

func TestAFileIsNamedAndUnlockedThroughTheAPI(t *testing.T) {
	srv := ydtest.New(t)
	srv.AddFile("ahNF6_YRiAkeZA", "countries_public.json", []byte(`{"de":"Germany"}`))
	c := NewClient(srv.URL, srv.Client())
	r := Resolver{Client: c}

	got := r.Inspect(context.Background(), []string{"https://yadi.sk/d/ahNF6_YRiAkeZA", "https://disk.yandex.ru/d/goneGoneGone"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "countries_public.json", Size: 16},
		{Availability: core.AvailOffline},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}

	l, err := c.Unlock(context.Background(), "https://disk.yandex.com/d/ahNF6_YRiAkeZA", "")
	if err != nil || l.URL != srv.URL+"/dl/ahNF6_YRiAkeZA/" || l.Name != "countries_public.json" || l.Size != 16 {
		t.Errorf("Unlock = %+v, %v", l, err)
	}
	if _, err := c.Unlock(context.Background(), "https://disk.yandex.ru/d/goneGoneGone", ""); !hoster.IsGone(err) {
		t.Errorf("a missing share unlocked with %v, want it gone", err)
	}
}

func TestAFolderOpensIntoEveryFileUnderItsNamePageByPage(t *testing.T) {
	srv := ydtest.New(t)
	srv.AddFolder("RJJgoQNFJlWO9Q", "mv-public", map[string][]byte{
		"/countries.json":        []byte("1"),
		"/readme.txt":            []byte("22"),
		"/subfolder/cities.json": []byte("333"),
		"/subfolder/deep/z.bin":  []byte("4444"),
	})
	c := NewClient(srv.URL, srv.Client())
	c.page = 2
	r := Resolver{Client: c}

	got, err := r.List(context.Background(), "https://disk.yandex.com/d/RJJgoQNFJlWO9Q", "")
	want := []resolver.Listing{
		{URL: "https://disk.yandex.ru/d/RJJgoQNFJlWO9Q/countries.json", Name: "countries.json", Size: 1, Folder: "mv-public"},
		{URL: "https://disk.yandex.ru/d/RJJgoQNFJlWO9Q/readme.txt", Name: "readme.txt", Size: 2, Folder: "mv-public"},
		{URL: "https://disk.yandex.ru/d/RJJgoQNFJlWO9Q/subfolder/cities.json", Name: "cities.json", Size: 3, Folder: "mv-public/subfolder"},
		{URL: "https://disk.yandex.ru/d/RJJgoQNFJlWO9Q/subfolder/deep/z.bin", Name: "z.bin", Size: 4, Folder: "mv-public/subfolder/deep"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("List = %+v, %v; want %+v", got, err, want)
	}

	l, err := c.Unlock(context.Background(), got[2].URL, "")
	if err != nil || l.URL != srv.URL+"/dl/RJJgoQNFJlWO9Q/subfolder/cities.json" || l.Size != 3 {
		t.Errorf("Unlock of a file in the folder = %+v, %v", l, err)
	}
	if _, err := c.Unlock(context.Background(), "https://disk.yandex.ru/d/RJJgoQNFJlWO9Q", ""); err == nil {
		t.Error("a folder unlocked as one download")
	}
	if files, err := r.List(context.Background(), got[0].URL, ""); err != nil || files != nil {
		t.Errorf("a file link listed %+v, %v; want nothing", files, err)
	}
}

func TestResolvingAsksNothing(t *testing.T) {
	srv := ydtest.New(t)
	r := Resolver{Client: NewClient(srv.URL, srv.Client())}
	res, err := r.Resolve(context.Background(), resolver.Request{URL: "https://yadi.sk/d/ahNF6_YRiAkeZA"})
	if err != nil || res.DirectURL != "https://disk.yandex.ru/d/ahNF6_YRiAkeZA" {
		t.Errorf("Resolve = %+v, %v", res, err)
	}
	if len(srv.Paths()) != 0 {
		t.Errorf("Resolve asked Yandex %v", srv.Paths())
	}
}

func TestADownloadLimitWaitsInsteadOfFailing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		w.Write([]byte(`{"error":"TooManyRequestsError","description":"Too Many Requests"}`))
	}))
	defer srv.Close()
	_, err := NewClient(srv.URL, srv.Client()).Unlock(context.Background(), "https://disk.yandex.ru/d/ahNF6_YRiAkeZA", "")
	var w *hoster.WaitError
	if !errors.As(err, &w) || w.Reason != core.ReasonLimit {
		t.Errorf("Unlock = %v, want a wait for the limit", err)
	}
}

func TestAFolderIsFollowedDownToALimitedDepth(t *testing.T) {
	srv := ydtest.New(t)
	srv.AddFolder("RJJgoQNFJlWO9Q", "top", map[string][]byte{
		"/a.bin":                              []byte("1"),
		strings.Repeat("/d", 40) + "/far.bin": []byte("2"),
	})
	got, err := Resolver{Client: NewClient(srv.URL, srv.Client())}.List(context.Background(), "https://disk.yandex.com/d/RJJgoQNFJlWO9Q", "")
	if err != nil || len(got) != 1 || got[0].Name != "a.bin" {
		t.Errorf("List = %+v, %v; want the file near the top alone", got, err)
	}
	if n := len(srv.Paths()); n > resolver.MaxDepth+1 {
		t.Errorf("asked for %d folders", n)
	}
}
