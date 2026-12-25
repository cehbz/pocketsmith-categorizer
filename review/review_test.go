package review

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/cehbz/pocketsmith-categorizer/attention"
	"github.com/cehbz/pocketsmith-categorizer/categorize"
	"github.com/cehbz/pocketsmith-categorizer/decide"
	"github.com/cehbz/pocketsmith-categorizer/ledger"
)

const (
	groceries ledger.CategoryID = iota + 1
	eatingOut
	transport
	travel
)

func filed(payee string, c ledger.CategoryID) ledger.Transaction {
	return ledger.Transaction{Payee: payee, State: ledger.State{Category: c}}
}

func waiting(payee string, c ledger.CategoryID, labels ...string) Transaction {
	return Transaction{Transaction: ledger.Transaction{ID: 7, Payee: payee, State: ledger.State{Category: c, NeedsReview: true, Labels: labels}}}
}

func TestItsOKTakesTheTransactionOutOfReviewAndChangesNothingElse(t *testing.T) {
	got, err := waiting("NOODLES", eatingOut, "auto-rule", "attention-large").ItsOK()
	want := ledger.State{Category: eatingOut, Labels: []string{"auto-rule", "attention-large"}}
	if err != nil || !got.Equal(want) {
		t.Errorf("ItsOK = %+v, %v, want %+v", got, err, want)
	}
}

func TestItsOKIsRefusedWithoutACategory(t *testing.T) {
	if _, err := waiting("NOODLES", 0).ItsOK(); !errors.Is(err, ErrNoCategory) {
		t.Errorf("ItsOK without a category = %v, want ErrNoCategory", err)
	}
}

func TestWrongGivesThePayeesNextLikeliestCategoryStillInReview(t *testing.T) {
	h := NewHistory([]ledger.Transaction{filed("RIDES CO", eatingOut), filed("RIDES CO", eatingOut), filed("RIDES CO", eatingOut),
		filed("RIDES CO", transport), filed("RIDES CO", transport), filed("RIDES CO", groceries), filed("OTHER SHOP", travel)})
	first := waiting("RIDES CO", eatingOut, "attention-large").Wrong(h)
	if want := (ledger.State{Category: transport, NeedsReview: true, Labels: []string{"attention-large"}}); !first.State.Equal(want) {
		t.Errorf("Wrong = %+v, want %+v", first.State, want)
	}
	if second := first.Wrong(h); second.State.Category != groceries {
		t.Errorf("Wrong twice gives %v, want groceries", second.State.Category)
	} else if third := second.Wrong(h); third.State.Category != 0 || !third.State.NeedsReview {
		t.Errorf("Wrong with none left = %+v, want no category, in review", third.State)
	}
}

func TestATransactionInReviewSaysNothingOfItsPayee(t *testing.T) {
	h := NewHistory([]ledger.Transaction{waiting("RIDES CO", transport).Transaction, filed("RIDES CO", groceries), filed("RIDES CO", 0)})
	if got := h.Likely(waiting("RIDES CO", eatingOut)); !slices.Equal(got, []ledger.CategoryID{groceries}) {
		t.Errorf("Likely = %v, want groceries alone", got)
	}
}

func TestPickingACategoryAfterWrongLeavesWhatTheUserChangingItInPocketSmithWould(t *testing.T) {
	h := NewHistory([]ledger.Transaction{filed("RIDES CO", transport)})
	tx := waiting("RIDES CO", eatingOut, "auto-rule", "holiday").Wrong(h)
	if tx.State.Owned() {
		t.Errorf("after Wrong the categorizer still owns %+v", tx.State)
	}
	want := ledger.State{Category: groceries, Labels: []string{"holiday", "auto-rule"}}
	if got := tx.Categorize(groceries); !got.Equal(want) {
		t.Errorf("Categorize = %+v, want %+v, so the rule learns of it", got, want)
	}
}

// always decides every transaction the same way.
type always ledger.CategoryID

func (a always) Decide(ledger.Transaction) (decide.Decision, bool) {
	return decide.Decision{Category: ledger.CategoryID(a), Label: "auto-rule", Source: "rule"}, true
}

func TestARunNeverGivesBackACategoryCalledWrong(t *testing.T) {
	a := Answers{7: {Wrong: []ledger.CategoryID{eatingOut}}}
	rejected := waiting("RIDES CO", transport).Transaction
	other := rejected
	other.ID = 8
	p := decide.Make([]ledger.Transaction{rejected, other}, []decide.Layer{a.Layer(always(eatingOut))}, map[int64]categorize.Change{}, time.Time{})
	if len(p.Undecided) != 1 || p.Undecided[0].ID != 7 || len(p.Changes) != 1 || p.Changes[0].Charge != 8 {
		t.Errorf("undecided %v, changes %v, want 7 undecided and 8 decided", p.Undecided, p.Changes)
	}
}

func TestATransactionAsksWhatItsReasonsNeedToKnow(t *testing.T) {
	onTrip := func(l string) bool { return l == "Island trip" }
	for _, c := range []struct {
		labels []string
		want   []string
	}{
		{[]string{"attention-undecided", "attention-no-grab-receipt"}, []string{"What was this? There is no Grab receipt to say."}},
		{[]string{"attention-undecided"}, []string{"What was this? The category is PocketSmith's guess."}},
		{[]string{"auto-rule", "attention-large"}, []string{"Is the amount right? It is more than usual."}},
		{[]string{"auto-trip", "holiday", "Island trip", "attention-trip", "attention-trip-unsure"}, []string{"Was this for Island trip, or at home?"}},
		{[]string{"auto-trip", "Island trip", "attention-trip"}, []string{"Was this for Island trip?"}},
		{[]string{"grab-auto", "attention-trip-unsure"}, []string{"Was this at home, or on a trip?"}},
		{[]string{"auto-trip", "trip-booking", "attention-trip"}, []string{"Which trip is this booking for?"}},
		{[]string{"attention-new-payee", "attention-duplicate"}, []string{"Do you know this payee? It is new.", "Were you charged twice? The same amount was charged within three days."}},
		{[]string{"holiday"}, nil},
	} {
		if got := waiting("RIDES CO", transport, c.labels...).Questions(onTrip, attention.Size{Absolute: 500}); !slices.Equal(got, c.want) {
			t.Errorf("%v asks %q, want %q", c.labels, got, c.want)
		}
	}
}

func TestAnAmountAlwaysLookedAtSaysSoRatherThanThatItIsUnusual(t *testing.T) {
	rent := waiting("LANDLORD", transport, string(attention.Large))
	for amount, want := range map[float64]string{-1600: "Is the amount right? It is $1,500 or more.", -1500: "Is the amount right? It is $1,500 or more.", -1499: "Is the amount right? It is more than usual."} {
		rent.Amount = amount
		if got := rent.Questions(func(string) bool { return false }, attention.Size{Absolute: 1500}); !slices.Equal(got, []string{want}) {
			t.Errorf("%v asks %q, want %q", amount, got, want)
		}
	}
}

func TestEveryReasonAsksAQuestion(t *testing.T) {
	asked := []string{"no evidence", "always large", "booking", "on a trip", "on a trip in doubt", "at home in doubt"}
	for _, r := range attention.Reasons {
		asked = append(asked, string(r))
	}
	for _, r := range asked {
		if asks[r] == "" {
			t.Errorf("questions.md has no question for %q", r)
		}
	}
}
