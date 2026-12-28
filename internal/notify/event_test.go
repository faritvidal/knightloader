package notify

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	kit "github.com/junkerderprovinz/parleyport/kit/notify"

	"github.com/junkerderprovinz/knightloader/internal/script"
)

func TestEventTellsWhatHappened(t *testing.T) {
	f := script.Firing{Trigger: script.TriggerTaskFailed, Task: &script.TaskView{Name: "a.mkv", Host: "1fichier.com", Error: "gone"}}
	e := Event(f, "Tower")
	if e.Kind != "task.failed" || e.Severity != kit.SeverityFailure || e.Title != "Download failed" || e.Body != "a.mkv" {
		t.Errorf("event = %+v", e)
	}
	if e.Fields["task.host"] != "1fichier.com" || e.Fields["instance"] != "Tower" || e.Fields["package.name"] != "" {
		t.Errorf("fields = %v", e.Fields)
	}
}

func TestSeverityFollowsTheOutcome(t *testing.T) {
	cases := []struct {
		f    script.Firing
		want kit.Severity
	}{
		{script.Firing{Trigger: script.TriggerTaskDone}, kit.SeveritySuccess},
		{script.Firing{Trigger: script.TriggerLinkAdded}, kit.SeverityInfo},
		{script.Firing{Trigger: script.TriggerQueueIdle}, kit.SeverityInfo},
		{script.Firing{Trigger: script.TriggerChecksumFailed}, kit.SeverityFailure},
		{script.Firing{Trigger: script.TriggerPackageDone, Package: &script.PackageView{Failed: 1}}, kit.SeverityFailure},
		{script.Firing{Trigger: script.TriggerPackageDone, Package: &script.PackageView{}}, kit.SeveritySuccess},
		{script.Firing{Trigger: script.TriggerExtractDone, Extract: &script.ExtractView{}}, kit.SeverityFailure},
		{script.Firing{Trigger: script.TriggerExtractEvent, Extract: &script.ExtractView{Event: script.ExtractStarted}}, kit.SeverityInfo},
		{script.Firing{Trigger: script.TriggerExtractEvent, Extract: &script.ExtractView{Event: script.ExtractFailed}}, kit.SeverityFailure},
		{script.Firing{Trigger: script.TriggerExtractEvent, Extract: &script.ExtractView{Event: script.ExtractDone, OK: true}}, kit.SeveritySuccess},
		{script.Firing{Trigger: script.TriggerReconnectDone, Reconnect: &script.ReconnectView{OK: true}}, kit.SeveritySuccess},
		{script.Firing{Trigger: script.TriggerCaptchaPending}, kit.SeverityWarning},
		{script.Firing{Trigger: script.TriggerAccountExpired}, kit.SeverityWarning},
	}
	for _, c := range cases {
		if got := severity(c.f); got != c.want {
			t.Errorf("%s: %s, want %s", c.f.Trigger, got, c.want)
		}
	}
}

func TestTestSendsToADisabledDraft(t *testing.T) {
	hit := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit <- struct{}{} }))
	defer srv.Close()
	r := Test(context.Background(), kit.Channel{ID: "1", Kind: kit.KindNtfy, Ntfy: &kit.Ntfy{URL: srv.URL + "/topic"}}, "Tower", nil)
	if !r.OK() {
		t.Fatalf("result = %+v", r)
	}
	select {
	case <-hit:
	default:
		t.Error("nothing was sent")
	}
}

func TestAnEventDoesNotCarryTheCredentialsOfALink(t *testing.T) {
	const link = "https://user:NAMELEAK@host.example/?apikey=KEYLEAK"
	e := Event(script.Firing{Trigger: script.TriggerTaskFailed, Task: &script.TaskView{
		Name: link, URL: link, Package: link, Error: `Get "` + link + `": refused`,
	}}, "box")
	if e.Fields["task.url"] != link {
		t.Errorf("task.url = %q, want the whole address for a template that asks for it", e.Fields["task.url"])
	}
	delete(e.Fields, "task.url")
	all := fmt.Sprintf("%+v", e)
	if strings.Contains(all, "NAMELEAK") || strings.Contains(all, "KEYLEAK") || !strings.Contains(all, "host.example") {
		t.Errorf("Event() = %s, want the address without its credentials", all)
	}
}

func TestAnUnpackingThatStartsIsNotReportedAsAFailure(t *testing.T) {
	e := Event(script.Firing{Trigger: script.TriggerExtractEvent,
		Extract: &script.ExtractView{Event: script.ExtractStarted, Name: "set.part1.rar"}}, "")
	if e.Title != "Unpacking started" || e.Body != "set.part1.rar" {
		t.Errorf("event = %q / %q", e.Title, e.Body)
	}
}
