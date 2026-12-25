package main

import (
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

// awaitingRun is grabRun without its rule, its receipt not yet come, on the day charge 11 is
// one day old, with Grab's charges waiting 14 days for a receipt.
func awaitingRun(t *testing.T) (*session, *fakeLedger, mailbox) {
	t.Helper()
	s, l := grabRun(t)
	s.rules = nil
	s.merchants[0].Wait = 14
	mail := s.receipts
	s.receipts = &fakeMailbox{}
	return s, l, mail
}

func waits(s ledger.State) bool { return s.HasLabelLike(evidence.Awaiting) }

func TestAChargeWhoseReceiptMayYetComeAsksNothing(t *testing.T) {
	newRunner, _ := runners(t)
	s, l, _ := awaitingRun(t)
	out := runOnce(t, newRunner(), s)
	if got := l.txs[11].State; !got.NeedsReview || got.Flagged() || !waits(got) {
		t.Errorf("a day old: %+v, want it in review without a reason, awaiting its receipt", got)
	}
	if strings.Contains(out, "GRAB") {
		t.Errorf("the report asks about it:\n%s", out)
	}
	s.today = mustParse("2026-11-15")
	l.updated = nil
	if runOnce(t, newRunner(), s); slices.Contains(l.updated, 11) {
		t.Errorf("13 days old: %+v, want it left as it was", l.txs[11].State)
	}
}

func TestAChargeWhoseReceiptNeverCameNeedsTheUser(t *testing.T) {
	newRunner, _ := runners(t)
	s, l, _ := awaitingRun(t)
	runOnce(t, newRunner(), s)
	s.today = mustParse("2026-11-16")
	out := runOnce(t, newRunner(), s)
	if got := l.txs[11].State; !got.NeedsReview || !got.HasLabel(evidence.NoReceipt("grab")) || waits(got) {
		t.Errorf("14 days old: %+v, want it in review for want of a receipt", got)
	}
	if !strings.Contains(out, "no Grab receipt") {
		t.Errorf("the report doesn't ask about it:\n%s", out)
	}
}

func TestAChargeWhoseReceiptComesWhileItWaitsIsFiled(t *testing.T) {
	newRunner, _ := runners(t)
	s, l, mail := awaitingRun(t)
	runOnce(t, newRunner(), s)
	if !waits(l.txs[11].State) {
		t.Fatalf("first run: %+v, want it awaiting its receipt", l.txs[11].State)
	}
	s.receipts = mail
	runOnce(t, newRunner(), s)
	if got := l.txs[11].State; got.Category != 21 || waits(got) || got.HasLabel(attention.Undecided) {
		t.Errorf("with its receipt: %+v, want the ride category and no longer waiting", got)
	}
}

func TestAChargeTheUserReviewsWhileItWaitsIsSettled(t *testing.T) {
	newRunner, _ := runners(t)
	s, l, _ := awaitingRun(t)
	runOnce(t, newRunner(), s)
	if !waits(l.txs[11].State) {
		t.Fatalf("first run: %+v, want it awaiting its receipt", l.txs[11].State)
	}
	x := l.txs[11]
	x.State.Category, x.State.NeedsReview = 5, false
	l.txs[11] = x
	s.today = mustParse("2026-11-16")
	runOnce(t, newRunner(), s)
	if got := l.txs[11].State; got.NeedsReview || got.Category != 5 || got.Flagged() || waits(got) {
		t.Errorf("14 days old: %+v, want the user's category, out of review", got)
	}
}

func TestAPayeeARuleNamesIsntNewUnlessTheRuleIsBroad(t *testing.T) {
	for _, c := range []struct {
		rule string
		want bool
	}{{"", false}, {"broad = true\n", true}} {
		newRunner, _ := runners(t)
		s, l := tripRun(t)
		l.txs[40] = ledger.Transaction{ID: 40, Date: mustParse("2026-11-01"), Amount: -5, Payee: "SHOPPAY *CORNER", Account: ledger.Account{Name: "Card"}, State: ledger.State{NeedsReview: true}}
		path := filepath.Join(t.TempDir(), "rules.toml")
		if err := os.WriteFile(path, []byte("[[rule]]\npayee = \"CORNER\"\ncategory = \"Shops\"\n"+c.rule), 0o600); err != nil {
			t.Fatal(err)
		}
		var err error
		if s.rules, err = rules.Load(path, []ledger.Category{{ID: 30, Title: "Shops"}}); err != nil {
			t.Fatal(err)
		}
		runOnce(t, newRunner(), s)
		if got := l.txs[40].State; got.Category != 30 || got.HasLabel(attention.NewPayee) != c.want {
			t.Errorf("with rule %q: %+v, want new payee %v", c.rule, got, c.want)
		}
	}
}
