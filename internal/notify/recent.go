package notify

import "time"

// recentDeliveries is how many outcomes each channel keeps, one per pill of
// the strip on the settings page.
const recentDeliveries = 10

// Outcome is how one message to a channel went.
type Outcome string

const (
	OutcomeDelivered Outcome = "delivered"
	OutcomeFailed    Outcome = "failed"
	// OutcomeWaiting is a message still being sent, its retries included.
	OutcomeWaiting Outcome = "waiting"
)

// Delivery is one message to a channel: when it was settled, or when it was
// started while it is still waiting.
type Delivery struct {
	At      time.Time `json:"at"`
	Outcome Outcome   `json:"outcome"`
}

// deliveries is a ring of a channel's last outcomes, the oldest overwritten
// first.
type deliveries struct {
	ring [recentDeliveries]Delivery
	// next is where the next one goes, n how many are kept.
	next, n int
}

func (r *deliveries) push(d Delivery) {
	r.ring[r.next] = d
	r.next = (r.next + 1) % len(r.ring)
	r.n = min(r.n+1, len(r.ring))
}

// unwait takes away the newest when it is a message still being sent.
func (r *deliveries) unwait() {
	last := (r.next + len(r.ring) - 1) % len(r.ring)
	if r.n == 0 || r.ring[last].Outcome != OutcomeWaiting {
		return
	}
	r.ring[last] = Delivery{}
	r.next = last
	r.n--
}

// settle puts a message's outcome in place of its waiting mark.
func (r *deliveries) settle(d Delivery) {
	r.unwait()
	r.push(d)
}

// list is every kept outcome, newest first.
func (r *deliveries) list() []Delivery {
	out := make([]Delivery, r.n)
	for i := range out {
		out[i] = r.ring[(r.next+len(r.ring)-1-i)%len(r.ring)]
	}
	return out
}
