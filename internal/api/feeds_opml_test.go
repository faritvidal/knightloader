package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/feed"
)

// opmlBody is a POST /api/feeds/opml body carrying a file that names urls,
// the first two inside a folder.
func opmlBody(urls ...string) string {
	var outlines []string
	for _, u := range urls {
		outlines = append(outlines, `<outline type="rss" text="Feed" xmlUrl="`+strings.ReplaceAll(u, "&", "&amp;")+`"/>`)
	}
	doc := `<?xml version="1.0"?><opml version="2.0"><head><title>Export</title></head><body>`
	if len(outlines) >= 2 {
		doc += `<outline text="Ordner">` + outlines[0] + outlines[1] + `</outline>` + strings.Join(outlines[2:], "")
	} else {
		doc += strings.Join(outlines, "")
	}
	b, _ := json.Marshal(map[string]string{"opml": doc + `</body></opml>`})
	return string(b)
}

func TestAnOPMLImportAddsWhatIsNewAndSeedsIt(t *testing.T) {
	t.Parallel()
	a, _, _, _, owner := groupServer(t)
	feeds := feedServer(t)
	if status, out := owner(http.MethodPut, "/api/feeds/subscriptions", `[{"url":"`+feeds.URL+`","excludeFilter":"Werbung"}]`); status != http.StatusOK {
		t.Fatalf("the first save answered %d: %s", status, out)
	}

	status, out := owner(http.MethodPost, "/api/feeds/opml", opmlBody(feeds.URL, feeds.URL+"/neu", "ftp://files.example/feed.xml"))
	var got opmlImport
	if status != http.StatusOK || json.Unmarshal(out, &got) != nil {
		t.Fatalf("the import answered %d: %s", status, out)
	}
	if got.Added != 1 || got.Duplicates != 1 || got.Unusable != 1 || len(got.Subscriptions) != 2 {
		t.Errorf("the import answered %s, want one added, one already there, one unusable", out)
	}
	rows := a.Settings.Get().Feeds
	if len(rows) != 2 || rows[0].ExcludeFilter != "Werbung" || rows[1].URL != feeds.URL+"/neu" || rows[1].Title != "Feed" {
		t.Fatalf("the settings hold %+v, want the old row untouched and the new one behind it", rows)
	}

	// A new row marks what its feed carries as seen and adds none of it.
	deadline := time.Now().Add(5 * time.Second)
	for {
		var health []feedRow
		_, out := owner(http.MethodGet, "/api/feeds", "")
		_ = json.Unmarshal(out, &health)
		if len(health) == 2 && health[1].Seeded {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the imported feed was never seeded: %s", out)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if staged := stagedWithin(a, 200*time.Millisecond); len(staged) != 0 {
		t.Errorf("the import staged %v", staged)
	}

	if status, out := owner(http.MethodPost, "/api/feeds/opml", opmlBody(feeds.URL)); status != http.StatusOK || !strings.Contains(string(out), `"added":0`) {
		t.Errorf("an import of nothing new answered %d: %s", status, out)
	}
}

func TestAFileThatNamesNoFeedIsRefusedWithACode(t *testing.T) {
	t.Parallel()
	_, _, _, _, owner := groupServer(t)
	for body, code := range map[string]string{
		`{"opml":"<rss version=\"2.0\"><channel></channel></rss>"}`: "opmlInvalid",
		opmlBody(): "opmlEmpty",
	} {
		status, out := owner(http.MethodPost, "/api/feeds/opml", body)
		var refusal struct {
			Code string `json:"code"`
		}
		if status != http.StatusBadRequest || json.Unmarshal(out, &refusal) != nil || refusal.Code != code {
			t.Errorf("%s answered %d: %s, want 400 with %s", body, status, out, code)
		}
	}
}

func TestAnOPMLExportLeavesOutWhatHasNoFeed(t *testing.T) {
	t.Parallel()
	_, _, _, member, owner := groupServer(t)
	feeds := feedServer(t)
	secret := feeds.URL + "/rss?passkey=abc123"
	rows := `[{"url":"` + feeds.URL + `","title":"Kellerfunk"},{"url":"` + secret + `"},` +
		`{"url":"https://www.youtube.com/channel/UCsXVk37bltHxD1rDPwtNM8Q/videos","kind":"channel","title":"Kurzgesagt"},` +
		`{"kind":"mediathek","mediathek":{"topic":"Tatort"}}]`
	if status, out := owner(http.MethodPut, "/api/feeds/subscriptions", rows); status != http.StatusOK {
		t.Fatalf("the save answered %d: %s", status, out)
	}

	export := func(call func(string, string, string) (int, []byte)) (opmlExport, []feed.Outline) {
		t.Helper()
		status, out := call(http.MethodGet, "/api/feeds/opml", "")
		var got opmlExport
		if status != http.StatusOK || json.Unmarshal(out, &got) != nil {
			t.Fatalf("the export answered %d: %s", status, out)
		}
		outlines, err := feed.ReadOPML(strings.NewReader(got.OPML))
		if err != nil {
			t.Fatalf("the export does not read back: %v\n%s", err, got.OPML)
		}
		return got, outlines
	}

	got, outlines := export(owner)
	if got.Exported != 3 || got.LeftOut != 1 || got.Hidden != 0 || len(outlines) != 3 {
		t.Errorf("the owner's export counts %+v with %d outlines, want three feeds and the search left out", got, len(outlines))
	}
	if outlines[1].URL != secret || outlines[2].URL != "https://www.youtube.com/feeds/videos.xml?channel_id=UCsXVk37bltHxD1rDPwtNM8Q" {
		t.Errorf("the owner's export holds %+v", outlines)
	}

	got, outlines = export(member)
	if got.Exported != 2 || got.Hidden != 1 || strings.Contains(got.OPML, "passkey") {
		t.Errorf("a member's export is %+v, want the private feed counted and kept out", got)
	}
	if len(outlines) != 2 || outlines[0].URL != feeds.URL {
		t.Errorf("a member's export holds %+v", outlines)
	}

	if status, out := member(http.MethodPost, "/api/feeds/opml", opmlBody(feeds.URL+"/b")); status != http.StatusOK || !strings.Contains(string(out), `"added":1`) {
		t.Errorf("a member's import answered %d: %s", status, out)
	}
}
