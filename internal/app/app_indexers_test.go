package app

import (
	"testing"
	"time"
)

// The phone app gives up on a call through the relay after 15 seconds
// (mobile/src/api/relayClient.ts). A search with one indexer that never
// answers has to come back before that, or the phone loses the results of
// the indexers that did answer.
func TestAnIndexerSearchAnswersBeforeThePhoneStopsWaiting(t *testing.T) {
	const phoneWait = 15 * time.Second
	const relayMargin = 3 * time.Second
	if indexerTimeout > phoneWait-relayMargin {
		t.Fatalf("a search waits up to %s for a slow indexer, but the phone stops waiting after %s", indexerTimeout, phoneWait)
	}
}
