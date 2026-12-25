package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cehbz/pocketsmith-categorizer/attention"
	"github.com/cehbz/pocketsmith-categorizer/evidence"
	"github.com/cehbz/pocketsmith-categorizer/ledger"
	"github.com/cehbz/pocketsmith-categorizer/rules"
)

// shopRun is tripRun with charge 40, much larger than its payee's earlier ones, waiting for
// review, and a rule in state that decides them all.
func shopRun(t *testing.T, state string) (*session, *fakeLedger) {
	t.Helper()
	s, l := tripRun(t)
	s.attention.Size.SD = 3
	for i, a := range []float64{-5, -5.2, -4.8, -5.1, -4.9, -5} {
		id := int64(30 + i)
		l.txs[id] = ledger.Transaction{ID: id, Date: mustParse("2026-09-10").AddDate(0, 0, i), Amount: a, Payee: "CORNER SHOP", Account: ledger.Account{Name: "Card"}, State: ledger.State{Category: 30}}
	}
	l.txs[40] = ledger.Transaction{ID: 40, Date: mustParse("2026-11-01"), Amount: -50, Payee: "CORNER SHOP", Account: ledger.Account{Name: "Card"}, State: ledger.State{NeedsReview: true}}
	path := filepath.Join(t.TempDir(), "rules.toml")
	if err := os.WriteFile(path, []byte("[[rule]]\npayee = \"CORNER SHOP\"\ncategory = \"Shops\"\n"+state), 0o600); err != nil {
		t.Fatal(err)
	}
	rs, err := rules.Load(path, []ledger.Category{{ID: 30, Title: "Shops"}})
	if err != nil {
		t.Fatal(err)
	}
	s.rules = rs
	return s, l
}

func runOnce(t *testing.T, r runner, s *session) string {
	t.Helper()
	var out strings.Builder
	if err := r.run(context.Background(), s, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	return out.String()
}

func reprice(l *fakeLedger, id int64, amount float64) {
	x := l.txs[id]
	x.Amount = amount
	l.txs[id] = x
}

func TestAChargeWhoseAmountIsNoLongerLargeLeavesReview(t *testing.T) {
	newRunner, _ := runners(t)
	s, l := shopRun(t, "")
	runOnce(t, newRunner(), s)
	if got := l.txs[40].State; !got.NeedsReview || !got.HasLabel(attention.Large) {
		t.Fatalf("first run: %+v, want it in review as large", got)
	}
	reprice(l, 40, -5)
	runOnce(t, newRunner(), s)
	if got := l.txs[40].State; got.NeedsReview || got.Flagged() || got.Category != 30 || !got.Owned() {
		t.Errorf("after the amount changed: %+v, want it decided and out of review", got)
	}
	l.updated = nil
	if runOnce(t, newRunner(), s); slices.Contains(l.updated, 40) {
		t.Errorf("the run after changes it again: %+v", l.txs[40].State)
	}
}

func TestAChargeInReviewWhoseAmountBecomesLargeSaysSoWithoutBeingReportedAgain(t *testing.T) {
	newRunner, _ := runners(t)
	s, l := shopRun(t, "state = \"tentative\"\n")
	reprice(l, 40, -5)
	runOnce(t, newRunner(), s)
	if got := l.txs[40].State; !got.NeedsReview || got.Flagged() {
		t.Fatalf("first run: %+v, want a tentative rule's charge in review without a reason", got)
	}
	reprice(l, 40, -50)
	out := runOnce(t, newRunner(), s)
	if got := l.txs[40].State; !got.NeedsReview || !got.HasLabel(attention.Large) {
		t.Errorf("after the amount changed: %+v, want it large", got)
	}
	if strings.Contains(out, "Review Reasons") {
		t.Errorf("a charge already in review is reported as new:\n%s", out)
	}
	reprice(l, 40, -5)
	runOnce(t, newRunner(), s)
	if got := l.txs[40].State; !got.NeedsReview || got.Flagged() {
		t.Errorf("once it isn't large: %+v, want it still in review for its tentative rule", got)
	}
}

func TestAChargeWhoseReceiptComesLaterIsNoLongerUndecided(t *testing.T) {
	newRunner, _ := runners(t)
	s, l := grabRun(t)
	s.rules = nil
	mail := s.receipts
	s.receipts = &fakeMailbox{}
	runOnce(t, newRunner(), s)
	if got := l.txs[11].State; !got.HasLabel(attention.Undecided) || !got.HasLabel(evidence.NoReceipt("grab")) {
		t.Fatalf("without its receipt: %+v, want it undecided for want of one", got)
	}
	s.receipts = mail
	runOnce(t, newRunner(), s)
	if got := l.txs[11].State; got.Category != 21 || got.HasLabel(attention.Undecided) || got.HasLabel(evidence.NoReceipt("grab")) {
		t.Errorf("with its receipt: %+v, want the ride category and neither reason", got)
	}
}
