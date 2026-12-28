package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/feed"
)

func TestAFeedRowSaysItsKindAndTitle(t *testing.T) {
	t.Parallel()
	_, _, _, _, owner := groupServer(t)
	feeds := feedServer(t)
	body := `[{"url":"` + feeds.URL + `","title":"Kellerfunk"}]`
	if status, out := owner(http.MethodPut, "/api/feeds/subscriptions", body); status != http.StatusOK {
		t.Fatalf("saving the subscriptions answered %d: %s", status, out)
	}
	status, out := owner(http.MethodGet, "/api/feeds", "")
	var rows []feedRow
	if status != http.StatusOK || json.Unmarshal(out, &rows) != nil || len(rows) != 1 {
		t.Fatalf("GET /api/feeds answered %d: %s", status, out)
	}
	if rows[0].Kind != feed.KindRSS || rows[0].Title != "Kellerfunk" {
		t.Errorf("row %+v", rows[0])
	}
}

func TestATestTakesAWholeRowAndSaysWhyAnEntryIsLeftOut(t *testing.T) {
	t.Parallel()
	_, _, _, _, owner := groupServer(t)
	feeds := feedServer(t)
	row, _ := json.Marshal(feed.Subscription{URL: feeds.URL, TitleFilter: "^Folge ", ExcludeFilter: "1$"})
	status, out := owner(http.MethodPost, "/api/feeds/test", string(row))
	if status != http.StatusOK {
		t.Fatalf("answered %d: %s", status, out)
	}
	var got feedTest
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]feed.Reason{"Folge 3": "", "Werbung": feed.ReasonInclude, "Folge 1": feed.ReasonExclude}
	for _, e := range got.Entries {
		if e.Reason != want[e.Title] || e.Matches != (e.Reason == "") {
			t.Errorf("%q: reason %q matches %v, want %q", e.Title, e.Reason, e.Matches, want[e.Title])
		}
	}
	if !strings.Contains(string(out), `"duration":0`) || strings.Contains(string(out), `"reason":""`) {
		t.Errorf("the entries do not carry their length, or a taken entry carries an empty reason: %s", out)
	}
	if got.Matched != 1 {
		t.Errorf("matched %d", got.Matched)
	}

	// A row the save would refuse is refused here as well.
	if status, out := owner(http.MethodPost, "/api/feeds/test", `{"url":"`+feeds.URL+`","minMinutes":9,"maxMinutes":3}`); status != http.StatusBadRequest {
		t.Errorf("an impossible length range answered %d: %s", status, out)
	}
}

func TestResolvingAPastedAddress(t *testing.T) {
	t.Parallel()
	_, _, _, _, owner := groupServer(t)
	feeds := feedServer(t)

	status, out := owner(http.MethodPost, "/api/feeds/resolve", `{"url":"https://mediathekviewweb.de/#query=%21ard%20%23tatort%20%3E80"}`)
	var mt feed.Resolved
	if status != http.StatusOK || json.Unmarshal(out, &mt) != nil {
		t.Fatalf("answered %d: %s", status, out)
	}
	if mt.Kind != feed.KindMediathek || mt.Mediathek == nil || mt.Mediathek.Channel != "ard" || mt.MinMinutes != 80 || mt.URL == "" {
		t.Errorf("a search resolved to %s", out)
	}

	status, out = owner(http.MethodPost, "/api/feeds/resolve", `{"url":"`+feeds.URL+`"}`)
	var rss feed.Resolved
	if status != http.StatusOK || json.Unmarshal(out, &rss) != nil || rss.Kind != feed.KindRSS || rss.Title != "Kellerfunk" || rss.URL != feeds.URL {
		t.Errorf("a feed resolved to %d %s", status, out)
	}
	if strings.Contains(string(out), `"channel"`) {
		t.Errorf("a plain feed offers a channel listing: %s", out)
	}

	dead := httptest.NewServer(http.NotFoundHandler())
	defer dead.Close()
	status, out = owner(http.MethodPost, "/api/feeds/resolve", `{"url":"`+dead.URL+`"}`)
	var failed struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	if status != http.StatusBadRequest || json.Unmarshal(out, &failed) != nil || failed.Error == "" || failed.Code != "feedNotFound" {
		t.Errorf("an address with nothing there answered %d: %s, want 400 with the code feedNotFound and the reason", status, out)
	}

	if status, out := owner(http.MethodPost, "/api/feeds/resolve", `{"url":"file:///etc/passwd"}`); status != http.StatusBadRequest {
		t.Errorf("a local file answered %d: %s", status, out)
	}
}

func TestTheSubscriptionsAreReadAndSavedOnTheirOwn(t *testing.T) {
	t.Parallel()
	a, downloads, _, _, owner := groupServer(t)
	feeds := feedServer(t)

	if status, out := owner(http.MethodGet, "/api/feeds/subscriptions", ""); status != http.StatusOK || strings.TrimSpace(string(out)) != "[]" {
		t.Fatalf("an instance following nothing answered %d: %s", status, out)
	}
	body := `[{"url":" ` + feeds.URL + ` ","excludeFilter":"Werbung","dir":"` + jsonPath(filepath.Join(downloads, "funk")) + `"},` +
		`{"kind":"mediathek","mediathek":{"topic":"Tatort"}}]`
	status, out := owner(http.MethodPut, "/api/feeds/subscriptions", body)
	if status != http.StatusOK {
		t.Fatalf("answered %d: %s", status, out)
	}
	var saved []feed.Subscription
	if err := json.Unmarshal(out, &saved); err != nil || len(saved) != 2 {
		t.Fatalf("the answer is not the stored rows: %s", out)
	}
	if saved[0].URL != feeds.URL || saved[1].URL == "" || saved[1].Mediathek.Quality != feed.QualityHD {
		t.Errorf("the rows were not cleaned as a settings save cleans them: %s", out)
	}
	if got := a.Settings.Get().Feeds; len(got) != 2 || got[0].ExcludeFilter != "Werbung" {
		t.Errorf("the settings hold %+v", got)
	}

	status, out = owner(http.MethodPut, "/api/feeds/subscriptions", `[{"url":"`+feeds.URL+`"},{"url":"`+feeds.URL+`/b","excludeFilter":"(["}]`)
	var refusal struct {
		Error string `json:"error"`
		Field string `json:"field"`
	}
	if status != http.StatusBadRequest || json.Unmarshal(out, &refusal) != nil || refusal.Field != "feeds.1" || refusal.Error == "" {
		t.Errorf("a broken pattern in the second row answered %d: %s", status, out)
	}
	if got := a.Settings.Get().Feeds; len(got) != 2 {
		t.Errorf("a refused save changed the settings to %+v", got)
	}
}

func TestAMemberSavesSubscriptionsOnlyIntoTheDownloadFolders(t *testing.T) {
	t.Parallel()
	a, downloads, _, member, owner := groupServer(t)
	feeds := feedServer(t)
	elsewhere := t.TempDir()
	rows := func(dir string) string {
		return `[{"url":"` + feeds.URL + `"},{"url":"` + feeds.URL + `/b","dir":"` + jsonPath(dir) + `"}]`
	}

	for _, route := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/feeds", ""},
		{http.MethodGet, "/api/feeds/subscriptions", ""},
		{http.MethodPost, "/api/feeds/test", `{"url":"` + feeds.URL + `"}`},
		{http.MethodPost, "/api/feeds/resolve", `{"url":"` + feeds.URL + `"}`},
	} {
		if status, out := member(route.method, route.path, route.body); status != http.StatusOK {
			t.Errorf("a member's %s %s answered %d: %s", route.method, route.path, status, out)
		}
	}

	if status, out := member(http.MethodPut, "/api/feeds/subscriptions", rows(filepath.Join(downloads, "funk"))); status != http.StatusOK {
		t.Fatalf("a member saving into the download folder answered %d: %s", status, out)
	}
	status, out := member(http.MethodPut, "/api/feeds/subscriptions", rows(elsewhere))
	var refusal struct {
		Code  string `json:"code"`
		Field string `json:"field"`
	}
	if !refusedForGroup(status, out) || json.Unmarshal(out, &refusal) != nil || refusal.Field != "feeds.1" {
		t.Errorf("a member saving into %s answered %d: %s", elsewhere, status, out)
	}
	if got := a.Settings.Get().Feeds; len(got) != 2 || got[1].Dir != filepath.Join(downloads, "funk") {
		t.Errorf("the refused save reached the settings: %+v", got)
	}
	if status, out := owner(http.MethodPut, "/api/feeds/subscriptions", rows(elsewhere)); status != http.StatusOK {
		t.Errorf("the owner saving into %s answered %d: %s", elsewhere, status, out)
	}
}

// jsonPath is a folder as it sits inside a JSON string.
func jsonPath(p string) string {
	b, _ := json.Marshal(p)
	return strings.Trim(string(b), `"`)
}

func TestAMemberSeesSubscriptionAddressesWithoutTheirSecrets(t *testing.T) {
	t.Parallel()
	a, _, _, member, owner := groupServer(t)
	feeds := feedServer(t)
	// A private feed answers only the passkey it was given.
	private := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("passkey") != "abc123" {
			http.Error(w, "wrong passkey", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Funk</title>` +
			`<item><title>Folge 1</title><link>https://example.invalid/e/1</link><guid>pf-1</guid></item></channel></rss>`))
	}))
	t.Cleanup(private.Close)
	secret := private.URL + "/rss?passkey=abc123&cat=4"
	masked := private.URL + "/rss?passkey=…&cat=4"
	if status, out := owner(http.MethodPut, "/api/feeds/subscriptions", `[{"url":"`+secret+`"},{"url":"`+feeds.URL+`/b"}]`); status != http.StatusOK {
		t.Fatalf("the owner's save answered %d: %s", status, out)
	}

	firstURL := func(call func(string, string, string) (int, []byte), path string) string {
		t.Helper()
		status, out := call(http.MethodGet, path, "")
		var rows []struct {
			URL string `json:"url"`
		}
		if status != http.StatusOK || json.Unmarshal(out, &rows) != nil || len(rows) == 0 {
			t.Fatalf("GET %s answered %d: %s", path, status, out)
		}
		return rows[0].URL
	}
	if got := firstURL(member, "/api/feeds/subscriptions"); got != masked {
		t.Errorf("a member reads the subscription as %q, want %q", got, masked)
	}
	if got := firstURL(member, "/api/feeds"); got != masked {
		t.Errorf("a member reads its health as %q, want %q", got, masked)
	}
	if got := firstURL(owner, "/api/feeds/subscriptions"); got != secret {
		t.Errorf("the owner reads the subscription as %q, want the full address", got)
	}
	status, out := member(http.MethodPost, "/api/feeds/test", `{"url":"`+masked+`"}`)
	var tested struct {
		Error string `json:"error"`
		Total int    `json:"total"`
	}
	if status != http.StatusOK || json.Unmarshal(out, &tested) != nil || tested.Error != "" || tested.Total == 0 {
		t.Errorf("a member testing the masked address answered %d: %s, want the stored feed fetched", status, out)
	}

	if status, out := member(http.MethodPut, "/api/feeds/subscriptions", `[{"url":"`+masked+`","title":"Funk"},{"url":"`+feeds.URL+`/b"}]`); status != http.StatusOK {
		t.Fatalf("a member saving the masked address back answered %d: %s", status, out)
	}
	if got := a.Settings.Get().Feeds[0]; got.URL != secret || got.Title != "Funk" {
		t.Errorf("after a member's edit the row is %q titled %q, want the stored address kept", got.URL, got.Title)
	}

	status, out = member(http.MethodPut, "/api/feeds/subscriptions", `[{"url":"`+private.URL+`/other?passkey=…"},{"url":"`+feeds.URL+`/b"}]`)
	var refusal struct {
		Field string `json:"field"`
	}
	if status != http.StatusBadRequest || json.Unmarshal(out, &refusal) != nil || refusal.Field != "feeds.0" {
		t.Errorf("a masked address that matches no subscription answered %d: %s", status, out)
	}

	fresh := private.URL + "/rss?passkey=new456"
	if status, out := member(http.MethodPut, "/api/feeds/subscriptions", `[{"url":"`+fresh+`"},{"url":"`+feeds.URL+`/b"}]`); status != http.StatusOK {
		t.Fatalf("a member entering a new address answered %d: %s", status, out)
	}
	if got := a.Settings.Get().Feeds[0].URL; got != fresh {
		t.Errorf("a member's new address was stored as %q, want %q", got, fresh)
	}
}

func TestAMemberTestingAPrivateFeedGetsItsLinksMasked(t *testing.T) {
	t.Parallel()
	_, _, _, member, owner := groupServer(t)
	private := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Funk</title>` +
			`<item><title>Folge 1</title><link>https://indexer.example/getnzb/1.nzb?i=1&amp;r=abc123</link><guid>pf-1</guid></item></channel></rss>`))
	}))
	t.Cleanup(private.Close)
	secret := private.URL + "/rss?t=5000&r=abc123"
	if status, out := owner(http.MethodPut, "/api/feeds/subscriptions", `[{"url":"`+secret+`"}]`); status != http.StatusOK {
		t.Fatalf("the owner's save answered %d: %s", status, out)
	}

	status, out := member(http.MethodPost, "/api/feeds/test", `{"url":"`+private.URL+`/rss?t=5000&r=…"}`)
	var tested feedTest
	if status != http.StatusOK || json.Unmarshal(out, &tested) != nil || len(tested.Entries) != 1 {
		t.Fatalf("a member's test answered %d: %s", status, out)
	}
	if strings.Contains(string(out), "abc123") {
		t.Errorf("a member's test carries the key: %s", out)
	}
	if _, out := owner(http.MethodPost, "/api/feeds/test", `{"url":"`+secret+`"}`); !strings.Contains(string(out), "abc123") {
		t.Errorf("the owner's test lost the link: %s", out)
	}
}

func TestARefusedFeedRowNeverQuotesTheKeyInItsAddress(t *testing.T) {
	t.Parallel()
	_, _, _, member, owner := groupServer(t)
	const secret, masked = "https://indexer.example/rss?t=5000&r=abc123", "https://indexer.example/rss?t=5000&r=…"
	if status, out := owner(http.MethodPut, "/api/feeds/subscriptions", `[{"url":"`+secret+`"}]`); status != http.StatusOK {
		t.Fatalf("the owner's save answered %d: %s", status, out)
	}
	for _, row := range []string{
		`{"url":"` + masked + `","titleFilter":"("}`,
		`{"url":"` + masked + `","kind":"other"}`,
		`{"url":"` + masked + `","minMinutes":9,"maxMinutes":3}`,
	} {
		for path, body := range map[string]string{"/api/feeds/test": row, "/api/feeds/subscriptions": "[" + row + "]"} {
			method := http.MethodPost
			if path == "/api/feeds/subscriptions" {
				method = http.MethodPut
			}
			status, out := member(method, path, body)
			if status != http.StatusBadRequest || strings.Contains(string(out), "abc123") {
				t.Errorf("%s with %s answered %d: %s", path, row, status, out)
			}
		}
	}
}

func TestAMemberSavingTwoFeedsThatMaskAlikeKeepsBoth(t *testing.T) {
	t.Parallel()
	a, _, _, member, owner := groupServer(t)
	feeds := feedServer(t)
	first, second := feeds.URL+"/rss?passkey=aaa", feeds.URL+"/rss?passkey=bbb"
	masked := feeds.URL + "/rss?passkey=…"
	if status, out := owner(http.MethodPut, "/api/feeds/subscriptions", `[{"url":"`+first+`"},{"url":"`+second+`"},{"url":"`+feeds.URL+`/b"}]`); status != http.StatusOK {
		t.Fatalf("the owner's save answered %d: %s", status, out)
	}

	if status, out := member(http.MethodPut, "/api/feeds/subscriptions", `[{"url":"`+masked+`"},{"url":"`+masked+`"},{"url":"`+feeds.URL+`/b","title":"B"}]`); status != http.StatusOK {
		t.Fatalf("a member's save answered %d: %s", status, out)
	}
	if got := a.Settings.Get().Feeds; len(got) != 3 || got[0].URL != first || got[1].URL != second {
		t.Fatalf("after a member's save the rows are %+v, want both private feeds kept", got)
	}

	status, out := member(http.MethodPut, "/api/feeds/subscriptions", `[{"url":"`+feeds.URL+`/b"},{"url":"`+feeds.URL+`/c"},{"url":"`+masked+`"}]`)
	if status != http.StatusBadRequest || !strings.Contains(string(out), `"field":"feeds.2"`) {
		t.Errorf("a masked address that could stand for two feeds answered %d: %s", status, out)
	}
	if got := a.Settings.Get().Feeds; len(got) != 3 {
		t.Errorf("the refused save reached the settings: %+v", got)
	}
	if status, out := member(http.MethodPost, "/api/feeds/test", `{"url":"`+masked+`"}`); status != http.StatusBadRequest {
		t.Errorf("testing a masked address that could stand for two feeds answered %d: %s", status, out)
	}
}
