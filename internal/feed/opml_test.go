package feed

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func readFixture(t *testing.T) []Outline {
	t.Helper()
	f, err := os.Open("testdata/subscriptions.opml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := ReadOPML(f)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestAnOPMLFileIsReadFlatWithEveryFeedItNames(t *testing.T) {
	want := []Outline{
		{URL: "https://kellerfunk.example/feed.xml", Title: "Kellerfunk"},
		{URL: "https://www.youtube.com/feeds/videos.xml?channel_id=UCsXVk37bltHxD1rDPwtNM8Q", Title: "Kurzgesagt"},
		{URL: "https://raumzeit.example/feed/mp3?a=1&b=2", Title: "Raumzeit & Co"},
		{URL: "https://kellerfunk.example/feed.xml", Title: "Kellerfunk again"},
		{URL: "https://github.example/owner/repo/releases.atom", Title: "Releases"},
		{URL: "ftp://files.example/feed.xml", Title: "Old FTP"},
	}
	got := readFixture(t)
	if len(got) != len(want) {
		t.Fatalf("read %+v, want %d feeds", got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("feed %d is %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestAFileThatIsNoOPMLIsRefused(t *testing.T) {
	for _, doc := range []string{
		kellerfunk(),
		"not xml at all",
		`<?xml version="1.0"?><opml version="2.0"><body><outline`,
	} {
		if _, err := ReadOPML(strings.NewReader(doc)); !errors.Is(err, ErrNotOPML) {
			t.Errorf("%.30q read with %v, want ErrNotOPML", doc, err)
		}
	}
	got, err := ReadOPML(strings.NewReader(`<opml version="1.0"><head/><body/></opml>`))
	if err != nil || len(got) != 0 {
		t.Errorf("an empty list read as %v, %v", got, err)
	}
}

func TestAnImportSkipsWhatIsSubscribedAlready(t *testing.T) {
	have := []Subscription{
		{URL: "https://kellerfunk.example/feed.xml", Title: "Mein Kellerfunk"},
		// The listing of the channel whose feed the file names.
		{URL: "https://www.youtube.com/channel/UCsXVk37bltHxD1rDPwtNM8Q/videos", Kind: KindChannel},
	}
	added, skipped := Import(have, readFixture(t))
	if len(added) != 2 || skipped.Duplicates != 3 || skipped.Unusable != 1 {
		t.Fatalf("added %+v, skipped %+v; want two feeds added, three already there and one unusable", added, skipped)
	}
	if added[0].URL != "https://raumzeit.example/feed/mp3?a=1&b=2" || added[0].Title != "Raumzeit & Co" || added[0].Kind != KindRSS {
		t.Errorf("first added row %+v", added[0])
	}
	if added[1].URL != "https://github.example/owner/repo/releases.atom" {
		t.Errorf("second added row %+v", added[1])
	}

	if added, skipped := Import(nil, []Outline{{URL: "HTTPS://Kellerfunk.Example/feed.xml"}, {URL: "https://kellerfunk.example/feed.xml"}}); len(added) != 1 || skipped.Duplicates != 1 {
		t.Errorf("one address spelled twice was added %d times", len(added))
	}
}

func TestAnExportCarriesEveryFeedAddressThereIs(t *testing.T) {
	subs := []Subscription{
		{URL: "https://kellerfunk.example/feed.xml?a=1&b=2", Title: "Kellerfunk & Freunde"},
		{URL: "https://www.youtube.com/channel/UCsXVk37bltHxD1rDPwtNM8Q/videos", Kind: KindChannel, Title: "Kurzgesagt"},
		// The same channel's feed, which the listing above already exports.
		{URL: "https://www.youtube.com/feeds/videos.xml?channel_id=UCsXVk37bltHxD1rDPwtNM8Q", Title: "Kurzgesagt"},
		{URL: "https://www.youtube.com/playlist?list=PLFs4vir_WsTwEd-nJgVJCZPNL3HALHHpF", Kind: KindChannel},
		{URL: "https://vimeo.example/channels/staffpicks", Kind: KindChannel},
		{URL: "https://mediathekviewweb.de/#query=%23tatort", Kind: KindMediathek, Mediathek: &Mediathek{Topic: "tatort"}},
	}
	outlines, leftOut := Export(subs)
	if leftOut != 2 {
		t.Errorf("left out %d, want the other site's channel and the Mediathek search", leftOut)
	}
	want := []Outline{
		{URL: "https://kellerfunk.example/feed.xml?a=1&b=2", Title: "Kellerfunk & Freunde"},
		{URL: "https://www.youtube.com/feeds/videos.xml?channel_id=UCsXVk37bltHxD1rDPwtNM8Q", Title: "Kurzgesagt"},
		{URL: "https://www.youtube.com/feeds/videos.xml?playlist_id=PLFs4vir_WsTwEd-nJgVJCZPNL3HALHHpF", Title: "https://www.youtube.com/playlist?list=PLFs4vir_WsTwEd-nJgVJCZPNL3HALHHpF"},
	}
	if len(outlines) != len(want) {
		t.Fatalf("exported %+v", outlines)
	}
	for i := range want {
		if outlines[i] != want[i] {
			t.Errorf("outline %d is %+v, want %+v", i, outlines[i], want[i])
		}
	}

	var buf bytes.Buffer
	if err := WriteOPML(&buf, "KnightLoader", time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC), outlines); err != nil {
		t.Fatal(err)
	}
	back, err := ReadOPML(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(back) != len(want) || back[0] != want[0] {
		t.Errorf("the written file reads back as %+v", back)
	}
}

func TestAFileWithMoreFeedsThanAReaderHoldsIsRefused(t *testing.T) {
	list := strings.Repeat(`<outline xmlUrl="http://a.example/"/>`, maxImport+1)
	if _, err := ReadOPML(strings.NewReader("<opml><body>" + list + "</body></opml>")); !errors.Is(err, ErrTooManyFeeds) {
		t.Errorf("err = %v, want ErrTooManyFeeds", err)
	}
}
