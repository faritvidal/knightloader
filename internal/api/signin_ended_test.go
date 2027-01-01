package api

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/apitoken"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/federation"
	kitfortress "github.com/junkerderprovinz/parleyport/kit/fortress"
	"github.com/junkerderprovinz/parleyport/kit/group"
	"github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/phrase"
	"github.com/junkerderprovinz/parleyport/kit/relay"
	"github.com/junkerderprovinz/parleyport/kit/signin"
)

// A reset ends what somebody else may hold: the phrase opens the group's
// routes without a password, and an MCP client's token reaches the tools.
func TestAResetLeavesThePairingGroupAndEndsTheMCPClients(t *testing.T) {
	t.Parallel()
	a := testApp(t)
	relayOff(t, a)
	old, _, err := phrase.New()
	if err != nil {
		t.Fatal(err)
	}
	if err := enterGroup(a, old); err != nil {
		t.Fatal(err)
	}
	before, _ := a.Accounts.Get(federation.SeedAccount)
	tok, secret, err := scopedToken(a, "assistant", []apitoken.Scope{apitoken.ScopeRead})
	if err != nil {
		t.Fatal(err)
	}

	if err := signInEnded(a)(context.Background(), "", signin.EndReset); err != nil {
		t.Fatal(err)
	}
	if after, _ := a.Accounts.Get(federation.SeedAccount); after == "" || after == before {
		t.Errorf("the connection secret after the reset is %q, want a new one", after)
	}
	if _, ok := a.APITokens.Check(secret); ok {
		t.Error("an MCP client's token outlived the reset")
	}
	if _, ok := a.MCPClients.ByToken(tok.ID); ok {
		t.Error("the MCP client is still set up after the reset")
	}
}

func TestAResetOutsideAGroupStartsNone(t *testing.T) {
	t.Parallel()
	a := testApp(t)
	if err := signInEnded(a)(context.Background(), "", signin.EndReset); err != nil {
		t.Fatal(err)
	}
	if secret, _ := a.Accounts.Get(federation.SeedAccount); secret != "" {
		t.Error("a reset put an instance that was in no group into one")
	}
}

// A new password changes who may sign in, not who holds the phrase or the
// assistant's token.
func TestANewPasswordKeepsTheGroupAndTheMCPClients(t *testing.T) {
	t.Parallel()
	a := testApp(t)
	relayOff(t, a)
	old, _, _ := phrase.New()
	if err := enterGroup(a, old); err != nil {
		t.Fatal(err)
	}
	before, _ := a.Accounts.Get(federation.SeedAccount)
	_, secret, err := scopedToken(a, "assistant", []apitoken.Scope{apitoken.ScopeRead})
	if err != nil {
		t.Fatal(err)
	}
	if err := signInEnded(a)(context.Background(), "", signin.EndPassword); err != nil {
		t.Fatal(err)
	}
	if after, _ := a.Accounts.Get(federation.SeedAccount); after != before {
		t.Error("a new password left the pairing group")
	}
	if _, ok := a.APITokens.Check(secret); !ok {
		t.Error("a new password ended an MCP client's token")
	}
}

// The MCP clients and devices an account set up end with the account: a
// newcomer from a sign-in service who is blocked, removed or given a lower
// role keeps none of the ways in KnightLoader keeps itself.
func TestWhatAnAccountSetUpEndsWhenTheAccountDoes(t *testing.T) {
	for _, what := range []signin.Ending{signin.EndBlocked, signin.EndRemoved, signin.EndRole, signin.EndRevoked} {
		t.Run(string(what), func(t *testing.T) {
			t.Parallel()
			a, _, _, _, _ := groupServer(t)
			assistant := func(account string) string {
				tok, secret, err := a.APITokens.CreateScoped("assistant", []apitoken.Scope{apitoken.ScopeRead})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := a.MCPClients.Add("other", tok.ID, account); err != nil {
					t.Fatal(err)
				}
				return secret
			}
			gone, kept := assistant("newcomer"), assistant("owner")
			approve(t, a, "phone-of-newcomer", member.KindMobile)
			approve(t, a, "phone-of-owner", member.KindMobile)
			if err := a.Federation.NoteApprover(idAs("phone-of-newcomer", member.KindMobile), "newcomer"); err != nil {
				t.Fatal(err)
			}
			if err := a.Federation.NoteApprover(idAs("phone-of-owner", member.KindMobile), "owner"); err != nil {
				t.Fatal(err)
			}

			if err := signInEnded(a)(context.Background(), "newcomer", what); err != nil {
				t.Fatal(err)
			}
			if _, ok := mcpToken(a, gone); ok {
				t.Error("the MCP client of the account that ended still reaches the tools")
			}
			if _, ok := mcpToken(a, kept); !ok {
				t.Error("another account's MCP client ended with it")
			}
			if a.Federation.StillMember(idAs("phone-of-newcomer", member.KindMobile)) {
				t.Error("the phone the account let in is still in the group")
			}
			if !a.Federation.StillMember(idAs("phone-of-owner", member.KindMobile)) {
				t.Error("a phone another account let in left the group with it")
			}
		})
	}
}

// Setting up an MCP client and letting a device into the group note who did
// it, so the ways in can end with that account.
func TestTheAccountThatSetSomethingUpIsNoted(t *testing.T) {
	t.Parallel()
	a, _, _, _, _ := groupServer(t)
	session := setPassword(t, a, "a-good-password")
	me := kitCall(t, a, http.MethodGet, "me", session, nil)
	var who struct {
		Account string `json:"account"`
	}
	if err := json.Unmarshal(me.Body.Bytes(), &who); err != nil || who.Account == "" {
		t.Fatalf("me = %d %s", me.Code, me.Body)
	}
	srv := httptest.NewServer(Handler(a))
	t.Cleanup(srv.Close)
	if code, out := call(t, session, http.MethodPost, srv.URL+"/api/mcp/clients", map[string]any{"kind": "claude-code", "name": "assistant", "scopes": []string{"read"}}); code/100 != 2 {
		t.Fatalf("setting up an MCP client = %d %s", code, out)
	}
	if clients := a.MCPClients.List(); len(clients) != 1 || clients[0].Account != who.Account {
		t.Errorf("the client is noted as %+v, want account %q", clients, who.Account)
	}

	key := keyOf("phone-pending").Public().(ed25519.PublicKey)
	id := member.ID(member.KindMobile, key)
	if err := groupOf(t, a).Import(group.Roster{Members: []group.Member{{ID: id, Kind: member.KindMobile, Key: key, State: group.StatePending}}}); err != nil {
		t.Fatal(err)
	}
	if code, out := call(t, session, http.MethodPost, srv.URL+"/api/connect/devices/"+id+"/approve", nil); code != http.StatusNoContent {
		t.Fatalf("approving the phone = %d %s", code, out)
	}
	if got := a.Federation.ApprovedBy(who.Account); !slices.Contains(got, id) {
		t.Errorf("the account let in %v, want the phone", got)
	}
}

// In a fortress the pairing lives under the fortress phrase, so a reset ends
// it there and changes that phrase, while the instance stays in the fortress
// as the member it was.
func TestAResetInAFortressEndsThePairingAndChangesThePhrase(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	defer srv.Close()
	ownRelay(t, a, srv.URL)
	phraseGroup(t, a)
	applyRelay(a)
	_, words := newWords(t)
	if code, raw := postJSON(t, http.MethodPost, srv.URL+"/api/fortress/join", map[string]string{"phrase": words}); code != http.StatusOK {
		t.Fatalf("join answered %d: %s", code, raw)
	}
	approve(t, a, "phone", member.KindMobile)
	phone := idAs("phone", member.KindMobile)
	if !a.Federation.StillMember(phone) {
		t.Fatal("the phone is not in the pairing before the reset")
	}
	fortress := fortressSecret(a)
	id := groupID(a)

	if err := signInEnded(a)(context.Background(), "", signin.EndReset); err != nil {
		t.Fatal(err)
	}
	if a.Federation.StillMember(phone) {
		t.Error("the phone paired before the reset still acts in the fortress")
	}
	if now := fortressSecret(a); now == nil || bytes.Equal(now, fortress) {
		t.Error("the fortress kept the phrase from before the reset")
	}
	if groupID(a) != id {
		t.Error("a reset brought the instance back to its fortress as a stranger")
	}
	if groupSecret(a) != nil {
		t.Error("the group on the old phrase is still open after the reset")
	}
}

func TestTheFortressFollowsAResetWhileAPhoneHearsToPairAgain(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	t.Cleanup(srv.Close)
	relayURL := ownRelay(t, a, srv.URL)
	old, words := newWords(t)
	if code, raw := postJSON(t, http.MethodPost, srv.URL+"/api/fortress/join", map[string]string{"phrase": words}); code != http.StatusOK {
		t.Fatalf("join answered %d: %s", code, raw)
	}
	approve(t, a, "phone", member.KindMobile)
	phone := idAs("phone", member.KindMobile)
	self := groupID(a)
	running, away := &keptSecret{}, &keptSecret{}
	awayStore := &memoryStore{}
	runningID, _ := keeperOpen(t, relayURL, old, "arrowloop", &memoryStore{}, running)
	awayID, fa := keeperOpen(t, relayURL, old, "bombvault", awayStore, away)
	waitFor(t, "everybody to know everybody", func() bool {
		g := fortressOf(a)
		return g != nil && knows(g.f, runningID) && knows(g.f, awayID) && knows(fa, self)
	})
	if err := fa.Close(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "BombVault to be away", func() bool {
		return !slices.ContainsFunc(fortressOf(a).f.Members(), func(m kitfortress.Member) bool { return m.ID == awayID && m.Online() })
	})

	if err := signInEnded(a)(context.Background(), "", signin.EndReset); err != nil {
		t.Fatal(err)
	}
	next := fortressSecret(a)
	if !bytes.Equal(running.kept(), next) {
		t.Error("the running app did not take the new phrase")
	}
	keeperOpen(t, relayURL, old, "bombvault", awayStore, away)
	waitFor(t, "the app that was away to take the new phrase", func() bool { return bytes.Equal(away.kept(), next) })

	waitFor(t, "the phone to hear that it has to pair again", func() bool {
		code, raw, err := relayCallOnce(t, relayURL, old, phone, self, keyOf("phone"),
			relay.ProxyCall{Method: http.MethodGet, Path: "/api/tasks", From: phone, Kind: member.KindMobile})
		return err == nil && code == http.StatusGone && string(raw) == retiredBody
	})
}

func TestAResetChangesThePhraseOfAFortressSteppedOutOf(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	t.Cleanup(srv.Close)
	ownRelay(t, a, srv.URL)
	old, words := newWords(t)
	if code, raw := postJSON(t, http.MethodPost, srv.URL+"/api/fortress/join", map[string]string{"phrase": words}); code != http.StatusOK {
		t.Fatalf("join answered %d: %s", code, raw)
	}
	approve(t, a, "phone", member.KindMobile)
	sendFortress(t, http.MethodPost, srv.URL, "/api/fortress/step-out")

	if err := signInEnded(a)(context.Background(), "", signin.EndReset); err != nil {
		t.Fatal(err)
	}
	if now := fortressSecret(a); now == nil || bytes.Equal(now, old) {
		t.Error("the fortress kept the phrase from before the reset")
	}
	if a.Federation.StillMember(idAs("phone", member.KindMobile)) {
		t.Error("the phone paired before the reset still acts")
	}
	if !steppedOut(a) {
		t.Error("the reset brought the instance back into the fortress")
	}
}

// Whoever opened the page before the first password could read the words, and
// the words stay, so the owner is told until the note is put away or the words
// change.
func TestTheFirstPasswordNotesThatTheWordsWereOpen(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	t.Cleanup(srv.Close)
	relayOff(t, a)
	words := phraseGroup(t, a)
	if got := connectInfoOf(t, "", srv.URL).OpenWords; got != "" {
		t.Errorf("without a password the note reads %q, want none", got)
	}
	session := setPassword(t, a, "a-good-password")
	if got := connectInfoOf(t, session, srv.URL).OpenWords; got != "group" {
		t.Errorf("after the first password the note reads %q, want group", got)
	}
	if !bytes.Equal(groupSecret(a), words) {
		t.Error("the first password changed the words")
	}
	if code, out := call(t, session, http.MethodDelete, srv.URL+"/api/connect/open-words", nil); code != http.StatusNoContent {
		t.Fatalf("putting the note away = %d %s", code, out)
	}
	if got := connectInfoOf(t, session, srv.URL).OpenWords; got != "" {
		t.Errorf("the note put away reads %q", got)
	}
}

func TestTheNoteAboutOpenWordsGoesWithTheWords(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	t.Cleanup(srv.Close)
	ownRelay(t, a, srv.URL)
	_, words := newWords(t)
	if code, raw := postJSON(t, http.MethodPost, srv.URL+"/api/fortress/join", map[string]string{"phrase": words}); code != http.StatusOK {
		t.Fatalf("join answered %d: %s", code, raw)
	}
	session := setPassword(t, a, "a-good-password")
	if got := connectInfoOf(t, session, srv.URL).OpenWords; got != "fortress" {
		t.Errorf("in a fortress the note reads %q, want fortress", got)
	}
	if _, _, err := changeFortressPhrase(context.Background(), a, nil); err != nil {
		t.Fatal(err)
	}
	if got := connectInfoOf(t, session, srv.URL).OpenWords; got != "" {
		t.Errorf("after the phrase changed the note reads %q", got)
	}
}

func TestTheFirstPasswordNotesNothingWithoutWords(t *testing.T) {
	t.Parallel()
	srv, a := testServer(t)
	t.Cleanup(srv.Close)
	session := setPassword(t, a, "a-good-password")
	if got := connectInfoOf(t, session, srv.URL).OpenWords; got != "" {
		t.Errorf("without words the note reads %q", got)
	}
}

func pendingPhone(t *testing.T, a *app.App, label string) string {
	t.Helper()
	key := keyOf(label).Public().(ed25519.PublicKey)
	id := member.ID(member.KindMobile, key)
	if err := groupOf(t, a).Import(group.Roster{Members: []group.Member{{ID: id, Kind: member.KindMobile, Key: key, State: group.StatePending}}}); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestADeviceAnMCPClientLetInIsNotedUnderItsAccount(t *testing.T) {
	t.Parallel()
	a, _, _, _, _ := groupServer(t)
	setPassword(t, a, "a-good-password")
	tok, secret, err := a.APITokens.CreateScoped("assistant", apitoken.AllScopes())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.MCPClients.Add("other", tok.ID, "newcomer"); err != nil {
		t.Fatal(err)
	}
	id := pendingPhone(t, a, "phone-pending")
	srv := httptest.NewServer(Handler(a))
	t.Cleanup(srv.Close)
	if code, out := call(t, secret, http.MethodPost, srv.URL+"/api/connect/devices/"+id+"/approve", nil); code != http.StatusNoContent {
		t.Fatalf("approving the phone = %d %s", code, out)
	}
	if got := a.Federation.ApprovedBy("newcomer"); !slices.Contains(got, id) {
		t.Errorf("the account let in %v, want the phone", got)
	}
}

func TestADeviceAnotherInstancePassesOnGoesWithTheAccountBehindIt(t *testing.T) {
	t.Parallel()
	_, a := testServer(t)
	older := signedBody(t, a, "instance-old", member.KindInstance)
	if err := a.Federation.NoteApprover(idAs("instance-old", member.KindInstance), "newcomer"); err != nil {
		t.Fatal(err)
	}
	approve(t, a, "phone-of-owner", member.KindMobile)
	for _, label := range []string{"phone-passed", "phone-of-owner"} {
		body, _ := json.Marshal(deviceDecision{Key: keyOf(label).Public().(ed25519.PublicKey), Kind: member.KindMobile})
		if status, answer := older(http.MethodPost, "/api/connect/devices/"+idAs(label, member.KindMobile)+"/approve", body); status != http.StatusNoContent {
			t.Fatalf("the approval of %s passed on = %d %s", label, status, answer)
		}
	}
	got := a.Federation.ApprovedBy("newcomer")
	if !slices.Contains(got, idAs("phone-passed", member.KindMobile)) {
		t.Errorf("the account let in %v, want the phone its instance passed on", got)
	}
	if slices.Contains(got, idAs("phone-of-owner", member.KindMobile)) {
		t.Error("a phone that was in already counts as let in by the account")
	}
}
