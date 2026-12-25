package main

import (
	"context"
	"strings"
	"testing"

	"github.com/cehbz/pocketsmith-categorizer/ledger"
	"github.com/cehbz/pocketsmith-categorizer/review"
)

func TestAPlacementCalledWrongStaysOffTheTripAndTheUsersCategoryStands(t *testing.T) {
	newRunner, _ := runners(t)
	s, l := tripRun(t)
	trip := first(t, newRunner, s)
	answered := review.Transaction{Transaction: l.txs[5]}.Wrong(review.NewHistory([]ledger.Transaction{{Payee: "NOODLES FARCITY", State: ledger.State{Category: 5}}}))
	l.txs[5] = answered.Transaction
	next := func() {
		t.Helper()
		r := newRunner()
		if answered.State.NeedsReview {
			r.answers = review.Answers{5: answered.Said}
		}
		var out strings.Builder
		if err := r.run(context.Background(), s, &out); err != nil {
			t.Fatalf("%v\n%s", err, out.String())
		}
	}
	next()
	if got := l.txs[5].State; got.Category != 5 || got.Owned() || !got.NeedsReview {
		t.Fatalf("the run after Wrong left %+v, want category 5, in review and not the categorizer's", got)
	}
	answered.State = answered.Categorize(6)
	l.txs[5] = answered.Transaction
	next()
	next()
	if got := l.txs[5].State; got.Category != 6 || got.NeedsReview || got.Owned() || !got.HasLabel(trip.Name) {
		t.Errorf("the runs after the user's category left %+v, want category 6, reviewed, the user's", got)
	}
}
