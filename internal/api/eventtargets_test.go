package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	kitnotify "github.com/junkerderprovinz/parleyport/kit/notify"

	"github.com/junkerderprovinz/knightloader/internal/notify"
	"github.com/junkerderprovinz/knightloader/internal/script"
)

func TestEachEventTargetListsHowItsRecentMessagesWent(t *testing.T) {
	t.Parallel()
	far := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer far.Close()
	srv, a := testServer(t)
	defer srv.Close()

	s := a.Settings.Get()
	s.NotifyChannels = []kitnotify.Channel{
		{ID: "1", Kind: kitnotify.KindWebhook, Enabled: true, On: kitnotify.OnAlways, Attempts: 1,
			Webhook: &kitnotify.Webhook{URL: far.URL, Method: "POST"}},
		{ID: "2", Kind: kitnotify.KindWebhook, Enabled: false, Webhook: &kitnotify.Webhook{URL: far.URL, Method: "POST"}},
	}
	if _, err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	a.Events.Publish(script.Firing{Trigger: script.TriggerTaskDone, At: time.Now(), Task: &script.TaskView{Name: "a"}})

	deadline := time.Now().Add(5 * time.Second)
	for {
		body := getBody(t, srv.URL+"/api/eventtargets")
		var rows []map[string]json.RawMessage
		if err := json.Unmarshal([]byte(body), &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != 2 {
			t.Fatalf("rows = %s, want both channels", body)
		}
		var sent []notify.Delivery
		if err := json.Unmarshal(rows[0]["recent"], &sent); err != nil {
			t.Fatalf("recent of the channel that sends: %v in %s", err, body)
		}
		if string(rows[1]["recent"]) != "[]" {
			t.Fatalf("recent of the switched off channel = %s, want []", rows[1]["recent"])
		}
		if _, ok := rows[0]["sent"]; !ok {
			t.Fatalf("the row lost its totals: %s", body)
		}
		if len(sent) == 1 && sent[0].Outcome == notify.OutcomeDelivered && !sent[0].At.IsZero() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("recent never showed the delivered message: %s", body)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
