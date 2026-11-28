package keep2share

import (
	"encoding/json"
	"testing"
	"time"
)

func TestAccountReadsTrafficAndQuotaReset(t *testing.T) {
	now := time.Date(2026, 11, 15, 15, 39, 0, 0, time.UTC)
	reset := now.Add(8*time.Hour + 24*time.Minute)
	raw := map[string]json.RawMessage{}
	put := func(k string, v any) {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		raw[k] = b
	}
	put("available_traffic", int64(88348718))
	put("traffic_limit", int64(98828288))
	put("account_expires", reset.Add(24*time.Hour).Unix())
	put("quota_reset_at_ts", reset.Unix())

	acct := accountFrom(raw, now)
	if !acct.Premium || !acct.TrafficKnown || acct.TrafficLeft != 88348718 || acct.TrafficMax != 98828288 {
		t.Fatalf("account = %+v", acct)
	}
	if !acct.QuotaReset.Equal(reset) {
		t.Fatalf("reset = %s, want %s", acct.QuotaReset, reset)
	}
}

func TestQuotaResetInIsADelay(t *testing.T) {
	now := time.Date(2026, 11, 15, 15, 39, 0, 0, time.UTC)
	raw := map[string]json.RawMessage{}
	b, _ := json.Marshal("30240")
	raw["quota_reset_in"] = b
	raw["available_traffic"] = []byte("0")
	raw["account_expires"] = []byte("false")

	acct := accountFrom(raw, now)
	want := now.Add(30240 * time.Second).UTC()
	if !acct.TrafficKnown || acct.TrafficLeft != 0 || !acct.QuotaReset.Equal(want) {
		t.Fatalf("account = %+v, want reset %s", acct, want)
	}
}

func TestFreeClientStandsDownWhileQuotaIsHeld(t *testing.T) {
	held := true
	r := FreeResolver{Host: Keep2Share, Skip: func() bool { return held }}
	link := "https://k2s.cc/file/" + fileID
	if r.Match(link) {
		t.Fatal("free client claimed a link while the daily allowance is spent")
	}
	held = false
	if !r.Match(link) {
		t.Fatal("free client stayed down after the allowance returned")
	}
}
