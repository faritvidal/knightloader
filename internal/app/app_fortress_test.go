package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/junkerderprovinz/parleyport/kit/status"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
)

// A backup app finds the member that runs in a container by this id, and
// only then stores the member's own backup with the container's.
func TestTheStatusNamesTheContainerKnightLoaderRunsIn(t *testing.T) {
	containerID := buildinfo.ContainerID
	t.Cleanup(func() { buildinfo.ContainerID = containerID })
	a, _ := newImportApp(t)

	for _, id := range []string{"e8fc22d4db7b5d0c1f3a9e6b2c4d8f0a1b3c5d7e9f0a2b4c6d8e0f1a3b5c7d9e", ""} {
		buildinfo.ContainerID = func() string { return id }
		snap, err := a.FortressSnapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if snap.Instance.Container != id {
			t.Errorf("the status names the container %q, want %q", snap.Instance.Container, id)
		}
	}
}

func TestTheStatusCarriesKnightLoadersLogo(t *testing.T) {
	a, _ := newImportApp(t)
	snap, err := a.FortressSnapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := status.CheckIcon(snap.App.Icon); err != nil || snap.App.Icon != Icon {
		t.Errorf("the status carries no logo: %v", err)
	}
}

func TestTheStatusNamesAccountsByTheirServiceAlone(t *testing.T) {
	a, _ := newImportApp(t)
	if err := a.SetAccountCredential("alldebrid", "work", accounts.Credential{APIKey: "k"}); err != nil {
		t.Fatal(err)
	}
	a.SetAccountLabel("alldebrid", "work", "SECRETLABEL")
	var id string
	for _, st := range a.AccountStates() {
		if st.Label == "SECRETLABEL" {
			id = st.ID
		}
	}
	doc, _ := json.Marshal(map[string][]string{needsDoneField: {"account:" + id}})
	if err := a.SetUIState("default", string(doc)); err != nil {
		t.Fatal(err)
	}
	snap, err := a.FortressSnapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	aside := false
	for _, acc := range snap.Inputs.Accounts {
		if acc.ID == id || strings.Contains(acc.Name, "SECRETLABEL") {
			t.Errorf("the status names the account %q, %q", acc.ID, acc.Name)
		}
		aside = aside || acc.Name == "AllDebrid" && snap.Inputs.Done["account:"+acc.ID]
	}
	if id == "" || !aside {
		t.Error("what the overview set aside for the account is not set aside in the status")
	}
}
