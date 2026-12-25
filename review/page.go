package review

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cehbz/pocketsmith-categorizer/attention"
	"github.com/cehbz/pocketsmith-categorizer/evidence"
	"github.com/cehbz/pocketsmith-categorizer/ledger"
	"github.com/cehbz/pocketsmith-categorizer/report"
	"github.com/cehbz/pocketsmith-categorizer/trips"
)

const (
	historyDays = 730            // of transactions the likely categories are drawn from
	historyAge  = 12 * time.Hour // after which the next look at the page reads them again
	offered     = 3              // likely categories a line offers beside the menu of all
)

// Ledger is what the page reads transactions from and writes the user's answers to.
type Ledger interface {
	Transactions(ctx context.Context, first, last time.Time, needsReview bool) ([]ledger.Transaction, error)
	Categories(ctx context.Context) ([]ledger.Category, error)
	Charge(ctx context.Context, id int64) (ledger.Charge, error)
	Update(ctx context.Context, id int64, s ledger.State) error
}

// Page serves the transactions waiting for review and carries out the user's answers.
type Page struct {
	Ledger  Ledger
	Answers string                     // the file the answers to transactions still in review are kept in
	Trips   func() (trips.List, error) // the user's trips, which the questions name
	Size    attention.Size             // when an amount is large, which the questions say
	Now     func() time.Time

	mu     sync.Mutex            // guards what follows and the answers' file, never held while the ledger is asked
	past   *past                 // the latest read, nil before the first
	next   *past                 // a read under way, nil when none is
	listed map[int64]Transaction // as the page last showed them
	before map[int64]Transaction // as they were before the last answer, to undo it
}

// past is a read of the ledger's categories and of how payees were filed, done once ready closes.
type past struct {
	ready   chan struct{}
	err     error
	at      time.Time
	history History
	titles  map[ledger.CategoryID]string
	menu    []ledger.Category
}

//go:embed page.html
var pageHTML string

var pageTemplate = template.Must(template.New("page").Parse(pageHTML))

// ServeHTTP shows the page or carries out an answer given on it. It answers only to a loopback
// name, so that no other site's name can be pointed at it.
func (p *Page) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil || host != "localhost" && host != "127.0.0.1" {
		http.Error(w, "not this page's address", http.StatusForbidden)
		return
	}
	var b bytes.Buffer
	switch r.Method + " " + r.URL.Path {
	case "GET /":
		p.Read()
		err = pageTemplate.Execute(&b, nil)
	case "GET /lines":
		err = p.lines(r.Context(), &b, r.FormValue("likely") != "")
	case "GET /count":
		var txs []ledger.Transaction
		if txs, err = p.waiting(r.Context()); err == nil {
			fmt.Fprint(&b, len(txs))
		}
	case "POST /answer":
		if r.Header.Get("Origin") != "http://"+r.Host {
			http.Error(w, "only the page itself can answer", http.StatusForbidden)
			return
		}
		err = p.answer(r, &b)
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("%s %s, transaction %q: %v", r.Method, r.URL.Path, r.FormValue("id"), err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'") // or its buttons could be clicked through another site
	w.Write(b.Bytes())
}

// Read starts reading the categories and the payees' history when there is no recent read,
// without waiting for it. The last one serves meanwhile.
func (p *Page) Read() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.next != nil || p.past != nil && p.Now().Sub(p.past.at) < historyAge {
		return
	}
	n := &past{ready: make(chan struct{}), at: p.Now()}
	p.next = n
	go func() {
		n.err = n.read(context.Background(), p.Ledger)
		p.mu.Lock()
		p.past, p.next = n, nil
		if n.err != nil {
			log.Printf("reading the payees' history: %v", n.err)
			p.past = nil // so the page says so, rather than serve an old one
		}
		p.mu.Unlock()
		close(n.ready)
	}()
}

func (n *past) read(ctx context.Context, l Ledger) error {
	var err error
	if n.menu, err = l.Categories(ctx); err != nil {
		return err
	}
	txs, err := l.Transactions(ctx, n.at.AddDate(0, 0, -historyDays), tomorrow(n.at), false)
	if err != nil {
		return err
	}
	n.titles = titles(n.menu)
	slices.SortFunc(n.menu, func(a, b ledger.Category) int {
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})
	n.history = NewHistory(txs)
	return nil
}

// tomorrow ends a read of the ledger, whose day may be ahead of this machine's.
func tomorrow(now time.Time) time.Time { return now.AddDate(0, 0, 1) }

// known is the last read of the past, waiting for the first.
func (p *Page) known(ctx context.Context) (*past, error) {
	p.Read()
	p.mu.Lock()
	last, next := p.past, p.next
	p.mu.Unlock()
	if last != nil {
		return last, nil
	}
	if next == nil { // it ended since Read
		return p.known(ctx)
	}
	select {
	case <-next.ready:
		return next, next.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// soFar is the last read of the past or, before the first is done, the categories' titles alone.
func (p *Page) soFar(ctx context.Context) (*past, error) {
	p.mu.Lock()
	last := p.past
	p.mu.Unlock()
	if last != nil {
		return last, nil
	}
	cats, err := p.Ledger.Categories(ctx)
	if err != nil {
		return nil, err
	}
	return &past{titles: titles(cats)}, nil
}

func titles(cats []ledger.Category) map[ledger.CategoryID]string {
	m := map[ledger.CategoryID]string{}
	for _, c := range cats {
		m[c.ID] = c.Title
	}
	return m
}

// waiting are the transactions waiting for the user, less those whose receipt may yet say what
// they were.
func (p *Page) waiting(ctx context.Context) ([]ledger.Transaction, error) {
	txs, err := p.Ledger.Transactions(ctx, time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), tomorrow(p.Now()), true)
	return slices.DeleteFunc(txs, func(t ledger.Transaction) bool { return t.State.HasLabelLike(evidence.Awaiting) }), err
}

// lines writes the transactions waiting for review as the ledger is now, with their likely
// categories and the menu of all when likely, else at once with neither.
func (p *Page) lines(ctx context.Context, b *bytes.Buffer, likely bool) error {
	read := p.soFar
	if likely {
		read = p.known
	}
	k, err := read(ctx)
	if err != nil {
		return err
	}
	txs, err := p.waiting(ctx)
	if err != nil {
		return err
	}
	slices.SortStableFunc(txs, func(a, b ledger.Transaction) int { return b.Date.Compare(a.Date) })
	p.mu.Lock()
	defer p.mu.Unlock()
	said, err := LoadAnswers(p.Answers)
	if err != nil {
		return err
	}
	list, err := p.Trips()
	if err != nil {
		return err
	}
	if !likely { // the page was just opened
		p.listed, p.before = map[int64]Transaction{}, map[int64]Transaction{}
	}
	view := struct {
		Lines []line
		Menu  []ledger.Category
	}{Menu: k.menu}
	for _, t := range txs {
		if was, shown := p.listed[t.ID]; likely && !(shown && was.State.Equal(t.State)) {
			continue // answered since, or new: the line shown stands
		}
		tx := Transaction{Transaction: t, Said: said[t.ID]}
		p.listed[t.ID] = tx
		view.Lines = append(view.Lines, p.line(k, list, tx, ""))
	}
	return pageTemplate.ExecuteTemplate(b, "lines", view)
}

// answer carries out the answer in r's form and writes the transaction's line as it then is. One
// given to a transaction that has changed since it was shown changes nothing.
func (p *Page) answer(r *http.Request, b *bytes.Buffer) error {
	id, err := strconv.ParseInt(r.FormValue("id"), 10, 64)
	p.mu.Lock()
	t, ok := p.listed[id]
	before, undoable := p.before[id]
	p.mu.Unlock()
	if err != nil || !ok {
		return fmt.Errorf("this page is out of date: reload it")
	}
	read := p.soFar
	if r.FormValue("say") == "wrong" { // the only answer the history decides
		read = p.known
	}
	k, err := read(r.Context())
	if err != nil {
		return err
	}
	now, err := p.Ledger.Charge(r.Context(), id)
	if err != nil {
		return err
	}
	if !now.State.Equal(t.State) || r.FormValue("shown") != strconv.FormatInt(int64(t.State.Category), 10) {
		t.State = now.State
		p.mu.Lock()
		defer p.mu.Unlock()
		p.listed[id] = t
		delete(p.before, id)
		return p.write(b, k, t, "It had changed since it was shown, so nothing was done.")
	}
	after := t
	switch r.FormValue("say") {
	case "ok":
		if after.State, err = t.ItsOK(); err != nil {
			return err
		}
	case "wrong":
		after = t.Wrong(k.history)
	case "category":
		c, err := strconv.ParseInt(r.FormValue("category"), 10, 64)
		if _, known := k.titles[ledger.CategoryID(c)]; err != nil || !known {
			return fmt.Errorf("no such category")
		}
		after.State = t.Categorize(ledger.CategoryID(c))
	case "undo":
		if !undoable {
			return fmt.Errorf("nothing to undo: reload the page")
		}
		after = before
	default:
		return fmt.Errorf("no such answer")
	}
	if err := p.keep(after); err != nil { // first, so that no run gives a rejected category back
		return err
	}
	if err := p.Ledger.Update(r.Context(), id, after.State); err != nil {
		return errors.Join(err, p.keep(t))
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.before, id)
	if r.FormValue("say") != "undo" {
		p.before[id] = t
	}
	p.listed[id] = after
	return p.write(b, k, after, "")
}

// keep records in the answers' file what the user has said of t.
func (p *Page) keep(t Transaction) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	a, err := LoadAnswers(p.Answers)
	if err != nil {
		return err
	}
	a.Keep(t)
	return a.Save(p.Answers)
}

// line is a transaction as the page shows it.
type line struct {
	ID                                     int64
	Date, Payee, Account, Amount, Category string
	Shown                                  ledger.CategoryID
	Note                                   string
	Questions                              []string // none until a run has judged it
	Likely                                 []ledger.Category
	Waiting, Undo, Credit                  bool
}

func (p *Page) line(k *past, list trips.List, t Transaction, note string) line {
	l := line{ID: t.ID, Date: t.Date.Format("Jan 2"), Payee: t.Payee, Account: t.Account.Name, Amount: report.Amount(t.Amount), Credit: t.Amount > 0,
		Category: k.titles[t.State.Category], Shown: t.State.Category, Note: note, Waiting: t.State.NeedsReview, Questions: t.Questions(list.Named, p.Size)}
	_, l.Undo = p.before[t.ID]
	for _, c := range k.history.Likely(t) {
		if title := k.titles[c]; title != "" && len(l.Likely) < offered {
			l.Likely = append(l.Likely, ledger.Category{ID: c, Title: title})
		}
	}
	return l
}

func (p *Page) write(b *bytes.Buffer, k *past, t Transaction, note string) error {
	list, err := p.Trips()
	if err != nil {
		return err
	}
	return pageTemplate.ExecuteTemplate(b, "line", p.line(k, list, t, note))
}
