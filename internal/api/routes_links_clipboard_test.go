package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/parleyport/kit/member"
)

func TestCopiedLinksWaitForTheOwnerAndGetTheirSessionsOnTheirStart(t *testing.T) {
	t.Parallel()
	a, _, _, _, _ := groupServer(t)
	browser := signedCall(t, a, "browser-mine", member.KindExtension)
	phone := signedCall(t, a, "phone-mine", member.KindMobile)
	const post, magnet = "https://www.patreon.com/posts/copied-1", "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"

	b, _ := json.Marshal(map[string]any{"links": post + "\n" + magnet, "clipboard": true})
	status, body := browser(http.MethodPost, "/api/links", string(b))
	var answer struct {
		Tasks []struct{ ID string }
		Held  []string
	}
	if status != http.StatusOK || json.Unmarshal([]byte(body), &answer) != nil {
		t.Fatalf("sending copied links = %d (%s)", status, body)
	}
	if len(answer.Tasks) != 1 || !slices.Equal(answer.Held, []string{magnet}) {
		t.Fatalf("the answer is %s, want the post added and the magnet held", body)
	}
	if addedByAdmin(t, a, post) {
		t.Error("a copied link may use the owner's sessions with nobody asked")
	}

	start, _ := json.Marshal(map[string]any{"ids": []string{answer.Tasks[0].ID}})
	if status, body := phone(http.MethodPost, "/api/tasks/pause", string(start)); status >= 300 {
		t.Fatalf("pausing = %d (%s)", status, body)
	}
	if status, body := phone(http.MethodPost, "/api/tasks/resume", string(start)); status >= 300 {
		t.Fatalf("a phone resuming = %d (%s)", status, body)
	}
	if addedByAdmin(t, a, post) {
		t.Error("a phone made a copied link the owner's")
	}
	if status, body := browser(http.MethodPost, "/api/tasks/resume", string(start)); status >= 300 {
		t.Fatalf("resuming = %d (%s)", status, body)
	}
	if !addedByAdmin(t, a, post) {
		t.Error("a copied link the owner resumed may not use the owner's sessions")
	}
}

func TestLinksOffTheClipboardStayOnTheInternetWhateverComesWithThem(t *testing.T) {
	t.Parallel()
	a, _, _, _, _ := groupServer(t)
	uncrawled(t, a)
	browser := signedCall(t, a, "browser-mine", member.KindExtension)
	send := func(more string) (int, string) {
		status, body := browser(http.MethodPost, "/api/links", `{"links":"`+lanFile+`","clipboard":true`+more+`}`)
		return status, string(body)
	}
	if status, body := send(`,"page":"http://192.168.1.1/"`); status != http.StatusOK || !strings.Contains(body, `"held":["`+lanFile+`"]`) {
		t.Errorf("a copied link with a page at home = %d (%s), want it held", status, body)
	}
	if status, body := send(`,"passwords":["a"]`); status != http.StatusBadRequest {
		t.Errorf("a copied link with passwords = %d (%s), want 400", status, body)
	}
	if added, _ := addedAndLeftOut(a); len(added) > 0 {
		t.Errorf("%q came into the list with nobody asked", added)
	}
}
