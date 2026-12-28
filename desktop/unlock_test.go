package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/lockbox"
)

func handedOver(t *testing.T, h handover) string {
	t.Helper()
	raw, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw) + "\n"
}

func TestAStartTakesOnlyTheHandoverOfItsOwnFolder(t *testing.T) {
	now := time.Now()
	box := openFolder(t, t.TempDir(), &memCredentials{})
	other := openFolder(t, t.TempDir(), &memCredentials{})
	text := func(b *lockbox.Box) string { return handedOver(t, newHandover(b.Key(), "open sesame", now)) }
	if h, err := readHandover(strings.NewReader(text(box)), box, now.Add(40*time.Second)); err != nil || h.Secret != "open sesame" {
		t.Fatalf("the handover was refused: %v", err)
	}
	for _, in := range []string{text(other), "", "{", `{"key":"` + box.Key().ID() + `","secret":"open sesame"}`} {
		if _, err := readHandover(strings.NewReader(in), box, now); err == nil {
			t.Errorf("a start took %q", in)
		}
	}
}

func TestAHandoverCountsOnlyForAMoment(t *testing.T) {
	now := time.Now()
	box := openFolder(t, t.TempDir(), &memCredentials{})
	h := newHandover(box.Key(), "open sesame", now)
	if _, err := readHandover(strings.NewReader(handedOver(t, h)), box, now.Add(time.Hour)); err == nil {
		t.Error("a start took a handover an hour old")
	}
	h.At = now.Add(time.Hour).Unix()
	if _, err := readHandover(strings.NewReader(handedOver(t, h)), box, now.Add(time.Hour)); err == nil {
		t.Error("a start took a handover with another time written in")
	}
}
