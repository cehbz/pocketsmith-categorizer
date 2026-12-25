// Package review is the user's answers to the transactions waiting for their review: whether
// each one's category is right, and when it isn't, which is.
package review

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cehbz/pocketsmith-categorizer/attention"
	"github.com/cehbz/pocketsmith-categorizer/decide"
	"github.com/cehbz/pocketsmith-categorizer/evidence"
	"github.com/cehbz/pocketsmith-categorizer/internal/wording"
	"github.com/cehbz/pocketsmith-categorizer/learn"
	"github.com/cehbz/pocketsmith-categorizer/ledger"
	"github.com/cehbz/pocketsmith-categorizer/report"
	"github.com/cehbz/pocketsmith-categorizer/trips"
)

// ErrNoCategory is an "it's ok" to a transaction without a category.
var ErrNoCategory = errors.New("it has no category yet: pick one")

// Transaction is one waiting for the user's review, with what they have said of it so far.
type Transaction struct {
	ledger.Transaction
	Said Said
}

// Said is what the user has said of a transaction still in review: the categories they called
// wrong, and the categorizer's labels it carried when they first did, which name what decided.
type Said struct {
	Wrong  []ledger.CategoryID `json:"wrong"`
	Labels []string            `json:"labels,omitempty"`
}

// ItsOK accepts the transaction's category: it leaves review.
func (t Transaction) ItsOK() (ledger.State, error) {
	if t.State.Category == 0 {
		return ledger.State{}, ErrNoCategory
	}
	return t.Categorize(t.State.Category), nil
}

// Questions are what the transaction's reasons for review ask the user; onTrip reports whether a
// label names one of the user's trips, and size is when an amount is large.
func (t Transaction) Questions(onTrip func(label string) bool, size attention.Size) []string {
	var qs []string
	missing := false // the evidence that would have decided it
	for _, l := range t.State.Labels {
		if p, ok := evidence.Phrase(l); ok {
			qs, missing = append(qs, strings.ReplaceAll(asks["no evidence"], "{evidence}", p)), true
		}
	}
	for _, r := range attention.Reasons {
		switch {
		case !t.State.HasLabel(string(r)), missing && r == attention.Undecided:
		case r == attention.Large:
			qs = append(qs, report.Large(asks, size, t.Amount))
		default:
			qs = append(qs, asks[string(r)])
		}
	}
	placed, unsure := t.State.HasLabel(trips.Placed), t.State.HasLabel(trips.Unsure)
	i := slices.IndexFunc(t.State.Labels, onTrip)
	switch {
	case placed && t.State.HasLabel(trips.Booking):
		qs = append(qs, asks["booking"])
	case unsure && i >= 0:
		qs = append(qs, strings.ReplaceAll(asks["on a trip in doubt"], "{trip}", t.State.Labels[i]))
	case unsure:
		qs = append(qs, asks["at home in doubt"])
	case placed && i >= 0:
		qs = append(qs, strings.ReplaceAll(asks["on a trip"], "{trip}", t.State.Labels[i]))
	}
	return qs
}

//go:embed questions.md
var questionsFile string

// asks is the question for each reason, from questions.md.
var asks = wording.Read(questionsFile)

// Categorize gives the transaction the user's category: it leaves review. Its labels are those the
// user changing it in PocketSmith would leave, the categorizer's included, by which the next run
// learns what decided wrongly.
func (t Transaction) Categorize(c ledger.CategoryID) ledger.State {
	labels := slices.Clone(t.State.Labels)
	if !t.State.Owned() {
		labels = append(labels, t.Said.Labels...)
	}
	return ledger.State{Category: c, Labels: labels}
}

// Wrong rejects the transaction's category: it takes the likeliest the user hasn't rejected, or
// none, and stays in review, no longer the categorizer's.
func (t Transaction) Wrong(h History) Transaction {
	if t.State.Owned() {
		t.Said.Labels = t.State.CategorizerLabels()
	}
	if t.State.Category != 0 {
		t.Said.Wrong = append(slices.Clone(t.Said.Wrong), t.State.Category)
	}
	next := ledger.State{NeedsReview: true, Labels: t.State.UserLabels()}
	if likely := h.Likely(t); len(likely) > 0 {
		next.Category = likely[0]
	}
	t.State = next
	return t
}

// History is how often each payee's transactions were filed under each category.
type History map[string]map[ledger.CategoryID]int

// NewHistory counts the reviewed transactions of txs.
func NewHistory(txs []ledger.Transaction) History {
	h := History{}
	for _, t := range txs {
		k := learn.PayeeKey(t.Payee)
		if k == "" || t.State.NeedsReview || t.State.Category == 0 {
			continue
		}
		if h[k] == nil {
			h[k] = map[ledger.CategoryID]int{}
		}
		h[k][t.State.Category]++
	}
	return h
}

// Likely is the categories t's payee was filed under, most often first, but for its own and
// those the user called wrong.
func (h History) Likely(t Transaction) []ledger.CategoryID {
	counts := h[learn.PayeeKey(t.Payee)]
	out := slices.DeleteFunc(slices.Collect(maps.Keys(counts)), func(c ledger.CategoryID) bool {
		return c == t.State.Category || slices.Contains(t.Said.Wrong, c)
	})
	slices.SortFunc(out, func(a, b ledger.CategoryID) int { return cmp.Or(counts[b]-counts[a], cmp.Compare(a, b)) })
	return out
}

// Answers is what the user has said of the transactions still in review, by transaction.
type Answers map[int64]Said

// LoadAnswers reads the answers kept at path; without the file there are none.
func LoadAnswers(path string) (Answers, error) {
	a := Answers{}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return a, nil
	}
	if err != nil {
		return nil, err
	}
	return a, json.Unmarshal(b, &a)
}

// Save keeps the answers at path, replacing the file whole.
func (a Answers) Save(path string) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// Keep records what the user has said of t while it is in review, and forgets it after.
func (a Answers) Keep(t Transaction) {
	delete(a, t.ID)
	if t.State.NeedsReview && len(t.Said.Wrong) > 0 {
		a[t.ID] = t.Said
	}
}

// Layer is l, but for the categories the user called wrong on a transaction.
func (a Answers) Layer(l decide.Layer) decide.Layer { return heeding{l, a} }

// heeding is a layer that abstains from the categories the user called wrong.
type heeding struct {
	decide.Layer
	answers Answers
}

func (h heeding) Decide(t ledger.Transaction) (decide.Decision, bool) {
	d, ok := h.Layer.Decide(t)
	if slices.Contains(h.answers[t.ID].Wrong, d.Category) {
		return decide.Decision{}, false
	}
	return d, ok
}
