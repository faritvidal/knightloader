package keep2share

import (
	"testing"
	"time"
)

const gb = 1_000_000_000

var refill = time.Date(2026, 12, 1, 5, 59, 59, 0, time.UTC)

func reading(left int64, reset time.Time) Account {
	return Account{Premium: true, TrafficKnown: true, TrafficLeft: left, QuotaReset: reset}
}

// A first reading in the middle of a day says what is left, not how much the
// day had, so no bar is drawn from it.
func TestAMidDayFirstReadingLearnsNoTotal(t *testing.T) {
	al := Allowance{}.learn(reading(12*gb, refill))
	if al.Total() != 0 {
		t.Errorf("learned %d from a mid-day reading, want nothing", al.Total())
	}
	if got := al.withTotal(reading(12*gb, refill)); got.TrafficMax != 0 {
		t.Errorf("the account got a total of %d with nothing learned", got.TrafficMax)
	}
}

// The first reading after a refill is the day's allowance; later readings of
// the same day only go down and are drawn against it.
func TestTheReadingAfterARefillIsTheDaysAllowance(t *testing.T) {
	al := Allowance{}.learn(reading(1*gb, refill))
	next := refill.Add(24 * time.Hour)
	al = al.learn(reading(50*gb, next))
	al = al.learn(reading(30*gb, next.Add(-3*time.Second)))
	if al.Total() != 50*gb {
		t.Fatalf("total = %d, want 50 GB", al.Total())
	}
	got := al.withTotal(reading(30*gb, next))
	if got.TrafficMax != 50*gb || got.TrafficLeft != 30*gb {
		t.Errorf("account = %d of %d, want 30 GB of 50 GB", got.TrafficLeft, got.TrafficMax)
	}
}

// A refill read from quota_reset_in moves by a few seconds between readings;
// that is the same day, not a new one.
func TestAFewSecondsOfJitterIsTheSameDay(t *testing.T) {
	al := Allowance{}.learn(reading(1*gb, refill))
	al = al.learn(reading(20*gb, refill.Add(4*time.Second)))
	if al.Total() != 0 {
		t.Errorf("a refill a few seconds later started a new day and learned %d", al.Total())
	}
}

// Downloads held back by a spent allowance start the moment it refills, so
// the day's first reading can come late. The day before still holds the
// total, and a smaller plan shows after two days.
func TestALateFirstReadingDoesNotShrinkTheTotal(t *testing.T) {
	day1 := refill.Add(24 * time.Hour)
	day2 := day1.Add(24 * time.Hour)
	day3 := day2.Add(24 * time.Hour)
	al := Allowance{}.learn(reading(1*gb, refill))
	al = al.learn(reading(50*gb, day1))
	al = al.learn(reading(42*gb, day2)) // eight GB already spent when read
	if al.Total() != 50*gb {
		t.Fatalf("total after a late reading = %d, want 50 GB", al.Total())
	}
	al = al.learn(reading(20*gb, day3)) // the plan is now 20 GB
	if al.Total() != 42*gb {
		t.Fatalf("total on the second smaller day = %d, want 42 GB", al.Total())
	}
	al = al.learn(reading(20*gb, day3.Add(24*time.Hour)))
	if al.Total() != 20*gb {
		t.Errorf("total after two 20 GB days = %d, want 20 GB", al.Total())
	}
}

// A remainder above the learned total widens the bar instead of overflowing.
func TestARemainderAboveTheTotalWidensTheBar(t *testing.T) {
	al := Allowance{Period: refill, DayMax: 20 * gb}
	got := al.withTotal(reading(25*gb, refill))
	if got.TrafficMax != 25*gb {
		t.Errorf("total = %d, want the 25 GB remainder", got.TrafficMax)
	}
}

// A total the site names itself is kept, and a reading with no refill time
// teaches nothing.
func TestASiteTotalAndAReadingWithoutRefillAreLeftAlone(t *testing.T) {
	al := Allowance{Period: refill, DayMax: 50 * gb}
	acct := reading(10*gb, refill)
	acct.TrafficMax = 100 * gb
	if got := al.withTotal(acct); got.TrafficMax != 100*gb {
		t.Errorf("the site's own total became %d", got.TrafficMax)
	}
	if got := al.learn(reading(80*gb, time.Time{})); got != al {
		t.Errorf("a reading without a refill changed the allowance to %+v", got)
	}
}

// The backend hands each reading's total to the account and reports what it
// learned, so the app can keep it across a restart.
func TestTheBackendLearnsAndReportsTheAllowance(t *testing.T) {
	b := &Backend{}
	b.SetAllowance(Allowance{Period: refill})
	var saved []Allowance
	b.OnAllowance = func(al Allowance) { saved = append(saved, al) }

	next := refill.Add(24 * time.Hour)
	got := b.withAllowance(reading(50*gb, next))
	if got.TrafficMax != 50*gb {
		t.Errorf("account total = %d, want 50 GB", got.TrafficMax)
	}
	b.withAllowance(reading(49*gb, next))
	if len(saved) != 1 || saved[0].DayMax != 50*gb {
		t.Errorf("reported %+v, want one report of the new day", saved)
	}
}
