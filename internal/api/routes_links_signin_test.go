package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/apitoken"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/parleyport/kit/member"
)

// addedByAdmin reports whether the task staged for link records an admin as
// the one who added it, which is what lets it use the owner's site sessions.
func addedByAdmin(t *testing.T, a *app.App, link string) bool {
	t.Helper()
	for _, task := range a.Tasks() {
		if task.URL == link {
			return task.AddedByAdmin
		}
	}
	t.Fatalf("%s was not staged", link)
	return false
}

func linkBody(link string) string {
	b, _ := json.Marshal(map[string]string{"links": link})
	return string(b)
}

// A token that may add and read, such as a friend's or an automation's, must
// not get KnightLoader to fetch what the owner's browser sessions open.
func TestOnlyAnAdminsLinksGoOutWithTheOwnersSessions(t *testing.T) {
	t.Parallel()
	a, _, _, _, _ := groupServer(t)
	session := setPassword(t, a, "a-good-password")
	_, adder, err := scopedToken(a, "friend", []apitoken.Scope{apitoken.ScopeAdd, apitoken.ScopeRead})
	if err != nil {
		t.Fatal(err)
	}
	_, admin, err := scopedToken(a, "script", []apitoken.Scope{apitoken.ScopeAdd, apitoken.ScopeAdmin})
	if err != nil {
		t.Fatal(err)
	}
	h := Handler(a)
	add := func(link string, sign func(*http.Request)) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/api/links", strings.NewReader(linkBody(link)))
		r.Host = "127.0.0.1:8080"
		r.Header.Set("Content-Type", "application/json")
		sign(r)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("adding %s = %d (%s)", link, w.Code, w.Body)
		}
	}
	bearer := func(secret string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+secret) }
	}
	add("https://www.patreon.com/posts/by-a-friend-1", bearer(adder))
	add("https://www.patreon.com/posts/by-a-script-2", bearer(admin))
	add("https://www.patreon.com/posts/by-the-owner-3", func(r *http.Request) {
		r.Header.Set("Cookie", session)
	})

	if addedByAdmin(t, a, "https://www.patreon.com/posts/by-a-friend-1") {
		t.Error("a link from a token that may only add and read may use the owner's sessions")
	}
	if !addedByAdmin(t, a, "https://www.patreon.com/posts/by-a-script-2") {
		t.Error("a link from an admin token may not use the owner's sessions")
	}
	if !addedByAdmin(t, a, "https://www.patreon.com/posts/by-the-owner-3") {
		t.Error("a link the signed-in owner added may not use the owner's sessions")
	}
}

// The owner's extension reads the sessions from the owner's own browser; a
// phone of the group holds no more than an add token's share.
func TestTheExtensionsLinksGoOutWithTheOwnersSessionsAndAPhonesDoNot(t *testing.T) {
	t.Parallel()
	a, _, _, _, _ := groupServer(t)
	browser := signedCall(t, a, "browser-mine", member.KindExtension)
	phone := signedCall(t, a, "phone-mine", member.KindMobile)

	if status, body := browser(http.MethodPost, "/api/links", linkBody("https://www.patreon.com/posts/from-the-browser-1")); status != http.StatusOK {
		t.Fatalf("the extension adding a link = %d (%s)", status, body)
	}
	if status, body := phone(http.MethodPost, "/api/links", linkBody("https://www.patreon.com/posts/from-the-phone-2")); status != http.StatusOK {
		t.Fatalf("the phone adding a link = %d (%s)", status, body)
	}
	if !addedByAdmin(t, a, "https://www.patreon.com/posts/from-the-browser-1") {
		t.Error("a link the owner's extension sent may not use the owner's sessions")
	}
	if addedByAdmin(t, a, "https://www.patreon.com/posts/from-the-phone-2") {
		t.Error("a link a phone of the group sent may use the owner's sessions")
	}
}

// A web page with a Click'n'Load button chooses its links itself, whichever
// client carries them here.
func TestLinksAWebPageChoseGetNoneOfTheOwnersReach(t *testing.T) {
	t.Parallel()
	a, _, _, _, _ := groupServer(t)
	browser := signedCall(t, a, "browser-mine", member.KindExtension)
	send := func(page string, links ...string) {
		t.Helper()
		for _, passwords := range [][]string{nil, {"secret"}} {
			b, _ := json.Marshal(map[string]any{"links": strings.Join(links, "\n"), "origin": "cnl", "page": page, "passwords": passwords})
			if status, body := browser(http.MethodPost, "/api/links", string(b)); status != http.StatusOK {
				t.Fatalf("links chosen by %s = %d (%s)", page, status, body)
			}
			links = append(links, links[0]+"?again")
		}
	}
	staged := func(link string) bool {
		return slices.ContainsFunc(a.Tasks(), func(task *core.Task) bool { return task.URL == link })
	}

	send("https://203.0.113.9", "https://www.patreon.com/posts/from-a-page-1", "http://192.168.1.1/one.bin")
	if addedByAdmin(t, a, "https://www.patreon.com/posts/from-a-page-1") {
		t.Error("a link a web page chose may use the owner's sessions")
	}
	if staged("http://192.168.1.1/one.bin") {
		t.Error("a page on the internet led into the home network")
	}
	send("http://192.168.1.20", "http://192.168.1.21/two.bin")
	if !staged("http://192.168.1.21/two.bin") {
		t.Error("a page in the home network could not send a link of the home network")
	}
}
