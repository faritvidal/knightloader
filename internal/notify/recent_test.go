package notify

import (
	"slices"
	"testing"
	"time"
)

func outcomes(ds []Delivery) []Outcome {
	out := make([]Outcome, len(ds))
	for i, d := range ds {
		out[i] = d.Outcome
	}
	return out
}

func TestTheRingKeepsTheLastTenNewestFirst(t *testing.T) {
	var r deliveries
	start := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	for i := range 13 {
		r.push(Delivery{At: start.Add(time.Duration(i) * time.Minute), Outcome: OutcomeDelivered})
	}
	got := r.list()
	if len(got) != recentDeliveries {
		t.Fatalf("kept %d, want %d", len(got), recentDeliveries)
	}
	for i, d := range got {
		if want := start.Add(time.Duration(12-i) * time.Minute); !d.At.Equal(want) {
			t.Errorf("list[%d] at %s, want %s", i, d.At, want)
		}
	}
}

func TestAnEmptyRingListsNothing(t *testing.T) {
	var r deliveries
	if got := r.list(); got == nil || len(got) != 0 {
		t.Errorf("list = %#v, want an empty slice", got)
	}
}

func TestAnOutcomeTakesThePlaceOfItsWaitingMark(t *testing.T) {
	var r deliveries
	r.push(Delivery{Outcome: OutcomeFailed})
	r.push(Delivery{Outcome: OutcomeWaiting})
	r.settle(Delivery{Outcome: OutcomeDelivered})
	if got, want := outcomes(r.list()), []Outcome{OutcomeDelivered, OutcomeFailed}; !slices.Equal(got, want) {
		t.Errorf("outcomes = %v, want %v", got, want)
	}
}

func TestAnOutcomeWithoutAWaitingMarkIsAdded(t *testing.T) {
	var r deliveries
	r.push(Delivery{Outcome: OutcomeFailed})
	r.settle(Delivery{Outcome: OutcomeDelivered})
	if got, want := outcomes(r.list()), []Outcome{OutcomeDelivered, OutcomeFailed}; !slices.Equal(got, want) {
		t.Errorf("outcomes = %v, want %v", got, want)
	}
}

func TestUnwaitLeavesASettledOutcome(t *testing.T) {
	var r deliveries
	r.unwait()
	r.push(Delivery{Outcome: OutcomeFailed})
	r.unwait()
	if got, want := outcomes(r.list()), []Outcome{OutcomeFailed}; !slices.Equal(got, want) {
		t.Errorf("outcomes = %v, want %v", got, want)
	}
	r.push(Delivery{Outcome: OutcomeWaiting})
	r.unwait()
	if got, want := outcomes(r.list()), []Outcome{OutcomeFailed}; !slices.Equal(got, want) {
		t.Errorf("after a waiting mark is cleared, outcomes = %v, want %v", got, want)
	}
}

func TestAWaitingMarkIsSettledAcrossTheWrap(t *testing.T) {
	var r deliveries
	for range recentDeliveries - 1 {
		r.push(Delivery{Outcome: OutcomeDelivered})
	}
	r.push(Delivery{Outcome: OutcomeWaiting})
	r.settle(Delivery{Outcome: OutcomeFailed})
	r.push(Delivery{Outcome: OutcomeWaiting})
	r.settle(Delivery{Outcome: OutcomeFailed})
	got := outcomes(r.list())
	if len(got) != recentDeliveries || got[0] != OutcomeFailed || got[1] != OutcomeFailed || got[2] != OutcomeDelivered {
		t.Errorf("outcomes = %v", got)
	}
}
