package review

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cehbz/pocketsmith-categorizer/evidence"
	"github.com/cehbz/pocketsmith-categorizer/ledger"
	"github.com/cehbz/pocketsmith-categorizer/trips"
)

func noTrips() (trips.List, error) { return nil, nil }

// memory is a ledger in memory.
type memory map[int64]ledger.Transaction

// slow is a ledger whose history doesn't come until it is let.
type slow struct {
	memory
	let chan struct{}
}

func (s slow) Transactions(ctx context.Context, first, last time.Time, needsReview bool) ([]ledger.Transaction, error) {
	if !needsReview {
		<-s.let
	}
	return s.memory.Transactions(ctx, first, last, needsReview)
}

func TestTheListComesBeforeTheHistoryItsLikelyCategoriesNeed(t *testing.T) {
	m := slow{memory{1: filed("RIDES CO", transport), 7: waiting("RIDES CO", eatingOut).Transaction}, make(chan struct{})}
	p := &Page{Ledger: m, Answers: filepath.Join(t.TempDir(), "answers.json"), Trips: noTrips, Now: time.Now}
	get := func(path string) string {
		return ask(t, p, httptest.NewRequest("GET", "http://localhost:8791"+path, nil), http.StatusOK)
	}
	get("/")
	if body := get("/lines"); !strings.Contains(body, "RIDES CO") || strings.Contains(body, "Transport") {
		t.Errorf("before the history the lines are %s", body)
	}
	if ask(t, p, answer("ok", "2"), http.StatusOK); m.memory[7].State.NeedsReview {
		t.Error("It's ok waits for the history")
	}
	ask(t, p, answer("undo", "2"), http.StatusOK)
	close(m.let)
	if body := get("/lines?likely=1"); !strings.Contains(body, "Transport</button>") {
		t.Errorf("with the history the lines are %s, want transport offered", body)
	}
}

func (m memory) Transactions(_ context.Context, _, _ time.Time, needsReview bool) ([]ledger.Transaction, error) {
	var out []ledger.Transaction
	for _, t := range m {
		if !needsReview || t.State.NeedsReview {
			out = append(out, t)
		}
	}
	return out, nil
}

func (m memory) Categories(context.Context) ([]ledger.Category, error) {
	return []ledger.Category{{ID: groceries, Title: "Groceries"}, {ID: eatingOut, Title: "Eating Out"}, {ID: transport, Title: "Transport"}}, nil
}

func (m memory) Charge(_ context.Context, id int64) (ledger.Charge, error) {
	return ledger.Charge{ID: id, State: m[id].State}, nil
}

func (m memory) Update(_ context.Context, id int64, s ledger.State) error {
	t := m[id]
	t.State = s
	m[id] = t
	return nil
}

// opened is a page a browser has loaded, over a ledger with one ride waiting, filed as eating
// out, whose payee was once filed as transport.
func opened(t *testing.T) (*Page, memory) {
	t.Helper()
	m := memory{1: filed("RIDES CO", transport), 7: waiting("RIDES CO", eatingOut, "attention-large").Transaction}
	p := &Page{Ledger: m, Answers: filepath.Join(t.TempDir(), "answers.json"), Trips: noTrips, Now: func() time.Time { return time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC) }}
	ask(t, p, httptest.NewRequest("GET", "http://localhost:8791/", nil), http.StatusOK)
	if body := ask(t, p, httptest.NewRequest("GET", "http://localhost:8791/lines", nil), http.StatusOK); !strings.Contains(body, "Is the amount right?") || !strings.Contains(body, "Eating Out") {
		t.Fatalf("lines = %s", body)
	}
	ask(t, p, httptest.NewRequest("GET", "http://localhost:8791/lines?likely=1", nil), http.StatusOK) // the history is read, so m is the test's alone
	return p, m
}

func ask(t *testing.T, p *Page, r *http.Request, status int) string {
	t.Helper()
	w := httptest.NewRecorder()
	p.ServeHTTP(w, r)
	if w.Code != status {
		t.Errorf("%s %s = %d %s, want %d", r.Method, r.URL, w.Code, w.Body, status)
	}
	return w.Body.String()
}

func answer(say, shown string) *http.Request {
	r := httptest.NewRequest("POST", "http://localhost:8791/answer", strings.NewReader(url.Values{"id": {"7"}, "say": {say}, "shown": {shown}, "category": {"1"}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "http://localhost:8791")
	return r
}

func TestAnAnswerOnThePageReachesTheLedgerAndCanBeUndone(t *testing.T) {
	for say, want := range map[string]ledger.State{
		"ok":       {Category: eatingOut, Labels: []string{"attention-large"}},
		"wrong":    {Category: transport, NeedsReview: true, Labels: []string{"attention-large"}},
		"category": {Category: groceries, Labels: []string{"attention-large"}},
	} {
		p, m := opened(t)
		was := m[7].State
		if body := ask(t, p, answer(say, "2"), http.StatusOK); !m[7].State.Equal(want) || !strings.Contains(body, "Undo") {
			t.Errorf("%s leaves %+v, want %+v; line %s", say, m[7].State, want, body)
		}
		shown := map[string]string{"ok": "2", "wrong": "3", "category": "1"}[say]
		if ask(t, p, answer("undo", shown), http.StatusOK); !m[7].State.Equal(was) {
			t.Errorf("undoing %s leaves %+v, want %+v", say, m[7].State, was)
		}
		if a, err := LoadAnswers(p.Answers); err != nil || len(a) != 0 {
			t.Errorf("undoing %s keeps %v, %v", say, a, err)
		}
	}
}

func TestACategoryCalledWrongIsRememberedUntilTheTransactionLeavesReview(t *testing.T) {
	p, _ := opened(t)
	ask(t, p, answer("wrong", "2"), http.StatusOK)
	if a, err := LoadAnswers(p.Answers); err != nil || len(a[7].Wrong) != 1 || a[7].Wrong[0] != eatingOut {
		t.Errorf("after Wrong the page keeps %v, %v, want eating out", a, err)
	}
	ask(t, p, answer("ok", "3"), http.StatusOK)
	if a, err := LoadAnswers(p.Answers); err != nil || len(a) != 0 {
		t.Errorf("after It's ok the page keeps %v, %v, want nothing", a, err)
	}
}

func TestAnAnswerToATransactionChangedSinceItWasShownDoesNothing(t *testing.T) {
	p, m := opened(t)
	changed := ledger.State{Category: groceries, NeedsReview: true}
	m.Update(context.Background(), 7, changed)
	if body := ask(t, p, answer("wrong", "2"), http.StatusOK); !m[7].State.Equal(changed) || !strings.Contains(body, "nothing was done") || !strings.Contains(body, "Groceries") {
		t.Errorf("ledger %+v, line %s", m[7].State, body)
	}
}

func TestOnlyThePageItselfOnThisMachineCanAnswer(t *testing.T) {
	p, m := opened(t)
	was := m[7].State
	foreign := answer("ok", "2")
	foreign.Header.Set("Origin", "https://example.com")
	ask(t, p, foreign, http.StatusForbidden)
	named := answer("ok", "2")
	named.Host = "example.com:8791"
	ask(t, p, named, http.StatusForbidden)
	if !m[7].State.Equal(was) {
		t.Errorf("a foreign answer left %+v", m[7].State)
	}
}

// broken is a ledger whose history can't be read.
type broken struct{ memory }

func (b broken) Transactions(ctx context.Context, first, last time.Time, needsReview bool) ([]ledger.Transaction, error) {
	if !needsReview {
		return nil, errors.New("history unreadable")
	}
	return b.memory.Transactions(ctx, first, last, needsReview)
}

func TestAHistoryThatCantBeReadIsSaidRatherThanAnOldOneServed(t *testing.T) {
	p, m := opened(t)
	ask(t, p, httptest.NewRequest("GET", "http://localhost:8791/lines?likely=1", nil), http.StatusOK)
	p.Ledger = broken{m}
	later := p.Now().Add(historyAge)
	p.Now = func() time.Time { return later }
	for range 100 { // the old one serves while the new is read
		w := httptest.NewRecorder()
		p.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:8791/lines?likely=1", nil))
		if w.Code == http.StatusBadGateway && strings.Contains(w.Body.String(), "history unreadable") {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Error("the page never says that the history can't be read")
}

func TestATransactionAwaitingItsReceiptIsntShown(t *testing.T) {
	w := waiting("RIDES CO", eatingOut).Transaction
	w.State.Labels = []string{evidence.AwaitingReceipt("rides")}
	p := &Page{Ledger: memory{7: w, 8: waiting("CORNER SHOP", eatingOut).Transaction}, Answers: filepath.Join(t.TempDir(), "answers.json"), Trips: noTrips, Now: time.Now}
	body := ask(t, p, httptest.NewRequest("GET", "http://localhost:8791/lines", nil), http.StatusOK)
	if strings.Contains(body, "RIDES CO") || !strings.Contains(body, "CORNER SHOP") {
		t.Errorf("the lines are %s, want only the shop's", body)
	}
}

func TestThePageCountsWhatItWouldShow(t *testing.T) {
	w := waiting("RIDES CO", eatingOut).Transaction
	w.State.Labels = []string{evidence.AwaitingReceipt("rides")}
	p := &Page{Ledger: memory{1: filed("CORNER SHOP", eatingOut), 7: w, 8: waiting("CORNER SHOP", eatingOut).Transaction, 9: waiting("BAKERY", eatingOut).Transaction}, Now: time.Now}
	if got := ask(t, p, httptest.NewRequest("GET", "http://localhost:8791/count", nil), http.StatusOK); got != "2" {
		t.Errorf("the count is %q, want 2", got)
	}
}
