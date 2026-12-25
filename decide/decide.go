// Package decide asks the categorizer's layers about each transaction and plans a run.
package decide

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/cehbz/pocketsmith-categorizer/categorize"
	"github.com/cehbz/pocketsmith-categorizer/ledger"
)

// Decision is a layer's category for a transaction.
type Decision struct {
	Category  ledger.CategoryID
	Label     string            // the deciding layer's label
	Source    string            // what decided, such as a rule's key
	Reason    categorize.Reason // why, for the run's report
	Clears    string            // a label the decision makes untrue, dropped with it
	Tentative bool              // the decision leaves the transaction's review as it was
}

// ApplyAll is the label by which the user asks that recategorizing a charge change the rule
// that decided it for the rule's past charges too; a correction drops it.
const ApplyAll = "apply-all"

// Layer decides a transaction's category or abstains.
type Layer interface {
	Decide(t ledger.Transaction) (Decision, bool)
}

// Suggestion is one of the user's transactions a layer would categorize differently.
type Suggestion struct {
	Transaction ledger.Transaction
	Decision    Decision
}

// Key identifies the suggestion: the transaction, the proposed category and what proposed it.
func (s Suggestion) Key() string {
	return fmt.Sprintf("suggest %d %d %s", s.Transaction.ID, s.Decision.Category, s.Decision.Source)
}

// Plan is what a run will do.
type Plan struct {
	Changes     []categorize.Change  // decisions for transactions in scope
	Corrections []categorize.Change  // categorizer labels removed where the user recategorized
	Undecided   []ledger.Transaction // needing review, no layer decided
	Flags       []categorize.Change  // transactions put in review without a decision change
	Suggestions []Suggestion         // the user's transactions a layer disagrees with
	tentative   map[int64]bool       // decided tentatively, so in review whatever the reasons
}

// Make plans a run over txs. set holds the change the journal last recorded for each
// transaction; a state that differs from the record's After and from its Before is the user's correction, whatever its date; since is the first date of the lookback
// for re-deciding.
func Make(txs []ledger.Transaction, layers []Layer, set map[int64]categorize.Change, since time.Time) Plan {
	var p Plan
	for _, t := range txs {
		owned := t.State.Owned()
		if rec, known := set[t.ID]; owned && known && rec.After.Category != t.State.Category && !t.State.Equal(rec.Before) {
			after := ledger.State{Category: t.State.Category, NeedsReview: t.State.NeedsReview, Labels: slices.DeleteFunc(t.State.UserLabels(), func(l string) bool { return l == ApplyAll })}
			p.Corrections = append(p.Corrections, categorize.Change{Charge: t.ID, Before: t.State, After: after})
			continue
		}
		d, decided := first(layers, t)
		if decided && d.Tentative {
			if p.tentative == nil {
				p.tentative = map[int64]bool{}
			}
			p.tentative[t.ID] = true
		}
		inScope := t.State.NeedsReview || owned && !t.Date.Before(since)
		switch {
		case inScope && decided:
			labels := slices.DeleteFunc(t.State.UserLabels(), func(l string) bool { return l == d.Clears })
			review := t.State.NeedsReview && (d.Tentative || slices.ContainsFunc(labels, ledger.IsAttentionLabel))
			after := ledger.State{Category: d.Category, NeedsReview: review, Labels: append(labels, d.Label)}
			if !t.State.Equal(after) {
				p.Changes = append(p.Changes, categorize.Change{Charge: t.ID, Before: t.State, After: after, Source: d.Source, Reason: d.Reason})
			}
		case inScope && t.State.NeedsReview:
			p.Undecided = append(p.Undecided, t)
		case !inScope && !owned && decided && d.Category != t.State.Category:
			p.Suggestions = append(p.Suggestions, Suggestion{Transaction: t, Decision: d})
		}
	}
	return p
}

func first(layers []Layer, t ledger.Transaction) (Decision, bool) {
	for _, l := range layers {
		if d, ok := l.Decide(t); ok {
			return d, true
		}
	}
	return Decision{}, false
}

// Merge concatenates lists, keeping the first copy of each transaction ID.
func Merge(lists ...[]ledger.Transaction) []ledger.Transaction {
	seen := map[int64]bool{}
	var out []ledger.Transaction
	for _, l := range lists {
		for _, t := range l {
			if !seen[t.ID] {
				seen[t.ID] = true
				out = append(out, t)
			}
		}
	}
	return out
}

// Flag puts the transactions with reasons in review, each gaining its reasons' labels. A
// planned decision keeps its change, which carries the flag; any other transaction gets a
// change of its own in Flags, in ID order. Corrections are left as they are.
func (p *Plan) Flag(txs map[int64]ledger.Transaction, reasons map[int64][]string) {
	planned := map[int64]bool{}
	for i, c := range p.Changes {
		planned[c.Charge] = true
		if rs := reasons[c.Charge]; len(rs) > 0 {
			p.Changes[i].After = flagged(c.After, rs)
		}
	}
	for _, c := range p.Corrections {
		planned[c.Charge] = true
	}
	for _, id := range slices.Sorted(maps.Keys(reasons)) {
		t, ok := txs[id]
		if planned[id] || !ok || len(reasons[id]) == 0 {
			continue
		}
		if after := flagged(t.State, reasons[id]); !after.Equal(t.State) {
			p.Flags = append(p.Flags, categorize.Change{Charge: id, Before: t.State, After: after})
		}
	}
}

// Renew gives each transaction in reasons, all in review already, those reasons in place of the
// ones it carries that renewable names. One left without any reason leaves review, unless its
// decision is tentative. Corrections are left as they are.
func (p *Plan) Renew(txs map[int64]ledger.Transaction, reasons map[int64][]string, renewable func(label string) bool) {
	at := map[int64]int{}
	for i, c := range p.Changes {
		at[c.Charge] = i
	}
	for _, id := range slices.Sorted(maps.Keys(reasons)) {
		if slices.ContainsFunc(p.Corrections, func(c categorize.Change) bool { return c.Charge == id }) {
			continue
		}
		before := txs[id].State
		s := before
		i, planned := at[id]
		if planned {
			s = p.Changes[i].After
		}
		stale := func(l string) bool { return renewable(l) && !slices.Contains(reasons[id], l) }
		after := s
		after.Labels = slices.DeleteFunc(slices.Clone(s.Labels), stale)
		if len(reasons[id]) > 0 {
			after = flagged(after, reasons[id])
		} else if len(after.Labels) < len(s.Labels) {
			after.NeedsReview = s.NeedsReview && (p.tentative[id] || after.Flagged())
		}
		if planned {
			p.Changes[i].After = after
		} else if !after.Equal(before) {
			p.Flags = append(p.Flags, categorize.Change{Charge: id, Before: before, After: after})
		}
	}
	p.Changes = slices.DeleteFunc(p.Changes, func(c categorize.Change) bool { return c.After.Equal(c.Before) })
}

// flagged is s in review with the reasons' labels added.
func flagged(s ledger.State, reasons []string) ledger.State {
	labels := slices.Clone(s.Labels)
	for _, r := range reasons {
		if !slices.Contains(labels, r) {
			labels = append(labels, r)
		}
	}
	return ledger.State{Category: s.Category, NeedsReview: true, Labels: labels}
}

// Place takes the trips layer's placements: a planned change to the same transaction takes
// the placement's After, Source and Reason, a change that leaves its transaction as it was is
// dropped, and any other placement becomes a change of its own. A transaction placed in a
// category the categorizer owns is no longer undecided; any other stays undecided as placed.
func (p *Plan) Place(placed []categorize.Change) {
	at := map[int64]int{}
	for i, c := range p.Changes {
		at[c.Charge] = i
	}
	decided := map[int64]bool{}
	after := map[int64]ledger.State{}
	for _, pl := range placed {
		after[pl.Charge] = pl.After
		if i, ok := at[pl.Charge]; ok {
			p.Changes[i].After, p.Changes[i].Source, p.Changes[i].Reason = pl.After, pl.Source, pl.Reason
		} else {
			at[pl.Charge] = len(p.Changes)
			p.Changes = append(p.Changes, pl)
		}
		if pl.After.Owned() && pl.After.Category != 0 {
			decided[pl.Charge] = true
		}
	}
	p.Changes = slices.DeleteFunc(p.Changes, func(c categorize.Change) bool { return c.After.Equal(c.Before) })
	p.Undecided = slices.DeleteFunc(p.Undecided, func(t ledger.Transaction) bool { return decided[t.ID] })
	for i, t := range p.Undecided {
		if s, ok := after[t.ID]; ok {
			p.Undecided[i].State = s
		}
	}
}

// Redecide asks the layers about each transaction a placement reverted, as the revert leaves
// it: a decision replaces the revert's After, Source and Reason, and a transaction no layer
// decides that the revert leaves in review is undecided once.
func (p *Plan) Redecide(reverted []ledger.Transaction, layers []Layer) {
	again := Make(reverted, layers, nil, time.Time{})
	at := map[int64]int{}
	for i, c := range p.Changes {
		at[c.Charge] = i
	}
	for id := range again.tentative {
		if p.tentative == nil {
			p.tentative = map[int64]bool{}
		}
		p.tentative[id] = true
	}
	decided := map[int64]bool{}
	for _, c := range again.Changes {
		decided[c.Charge] = true
		if i, ok := at[c.Charge]; ok {
			p.Changes[i].After, p.Changes[i].Source, p.Changes[i].Reason = c.After, c.Source, c.Reason
		}
	}
	p.Undecided = slices.DeleteFunc(p.Undecided, func(t ledger.Transaction) bool { return decided[t.ID] })
	for _, t := range again.Undecided {
		if !slices.ContainsFunc(p.Undecided, func(u ledger.Transaction) bool { return u.ID == t.ID }) {
			p.Undecided = append(p.Undecided, t)
		}
	}
}
