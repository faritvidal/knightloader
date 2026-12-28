package api

import (
	"context"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/bridge"
)

func TestABridgeDeliversLinksToAnInstanceWithAPassword(t *testing.T) {
	srv, a := testServer(t)
	defer srv.Close()
	setPassword(t, a, signInPassword)

	b, err := bridge.New(bridge.Options{Remote: srv.URL, Password: signInPassword, Timeout: 20 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Check(context.Background()); err != nil {
		t.Fatalf("Check: %v", err)
	}
	b.AddLinksCnL([]string{"https://host.example/a.rar"}, "CnL", nil, "")
	if got := a.Tasks(); len(got) != 1 || got[0].URL != "https://host.example/a.rar" {
		t.Errorf("tasks = %+v, want the one link the bridge sent", got)
	}
}

func TestABridgeWithAPasswordAcceptsAnInstanceWithoutOne(t *testing.T) {
	srv, _ := testServer(t)
	defer srv.Close()

	b, err := bridge.New(bridge.Options{Remote: srv.URL, Password: signInPassword, Timeout: 20 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Check(context.Background()); err != nil {
		t.Errorf("Check: %v", err)
	}
}
