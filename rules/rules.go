// Package rules is the categorizer's explicit rules layer.
package rules

import (
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/cehbz/pocketsmith-categorizer/categorize"
	"github.com/cehbz/pocketsmith-categorizer/decide"
	"github.com/cehbz/pocketsmith-categorizer/internal/day"
	"github.com/cehbz/pocketsmith-categorizer/ledger"
)

// Label marks the rules layer's decisions.
const Label = "auto-rule"

// A rule's states: a tentative rule's decisions leave review as it was, a confirmed rule's
// take a charge out of review, and a rejected rule decides nothing but still covers its payees.
const (
	Tentative = "tentative"
	Confirmed = "confirmed"
	Rejected  = "rejected"
)

// Rule gives a category to the transactions that meet all its conditions.
type Rule struct {
	Payee    string    `toml:"payee"`    // Go regular expression matched against the payee
	Account  string    `toml:"account"`  // account name
	Type     string    `toml:"type"`     // "debit" or "credit"
	Min      float64   `toml:"min"`      // smallest absolute amount
	Max      float64   `toml:"max"`      // largest absolute amount; zero means no limit
	Days     []int     `toml:"days"`     // first and last day of the month, inclusive; empty means any day
	Category string    `toml:"category"` // category title
	State    string    `toml:"state"`    // "tentative", "confirmed" or "rejected"; empty means confirmed
	From     time.Time `toml:"from"`     // first date the rule decides; zero means any date
	Broad    bool      `toml:"broad"`    // it covers a kind of payee, such as every cafe, rather than one

	payee *regexp.Regexp
	id    ledger.CategoryID
}

// Rules is an ordered rule list; the first match decides.
type Rules []Rule

type file struct {
	Rule []Rule `toml:"rule"`
}

// Load reads a rules file and checks every rule, resolving category titles against categories.
func Load(path string, categories []ledger.Category) (Rules, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("rules %s: %w", path, err)
	}
	return parse(string(b), path, categories)
}

// parse is Load's work on text, which errors name as name.
func parse(text, name string, categories []ledger.Category) (Rules, error) {
	var f file
	md, err := toml.Decode(text, &f)
	if err != nil {
		return nil, fmt.Errorf("rules %s: %w", name, err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, len(undecoded))
		for i, k := range undecoded {
			keys[i] = k.String()
		}
		return nil, fmt.Errorf("rules %s: unknown keys %s", name, strings.Join(keys, ", "))
	}
	ids := make(map[string]ledger.CategoryID, len(categories))
	for _, c := range categories {
		ids[c.Title] = c.ID
	}
	for i := range f.Rule {
		if err := f.Rule[i].check(ids); err != nil {
			return nil, fmt.Errorf("rules %s: rule %d: %w", name, i+1, err)
		}
	}
	return Rules(f.Rule), nil
}

func (r *Rule) check(ids map[string]ledger.CategoryID) error {
	if r.Payee == "" && r.Account == "" {
		return errors.New("needs a payee or an account")
	}
	if r.Payee != "" {
		re, err := regexp.Compile(r.Payee)
		if err != nil {
			return err
		}
		r.payee = re
	}
	switch r.Type {
	case "", "debit", "credit":
	default:
		return fmt.Errorf("type %q is neither debit nor credit", r.Type)
	}
	if r.Min < 0 || r.Max < 0 || r.Max != 0 && r.Min > r.Max {
		return fmt.Errorf("amount range %v to %v", r.Min, r.Max)
	}
	if len(r.Days) != 0 && (len(r.Days) != 2 || r.Days[0] < 1 || r.Days[1] > 31 || r.Days[0] > r.Days[1]) {
		return fmt.Errorf("days %v is not a first and last day of the month", r.Days)
	}
	switch r.State {
	case "", Tentative, Confirmed, Rejected:
	default:
		return fmt.Errorf("state %q is not tentative, confirmed or rejected", r.State)
	}
	if !r.From.IsZero() {
		r.From = time.Date(r.From.Year(), r.From.Month(), r.From.Day(), 0, 0, 0, 0, time.UTC)
	}
	id, ok := ids[r.Category]
	if !ok {
		return fmt.Errorf("category %q is not a PocketSmith category", r.Category)
	}
	r.id = id
	return nil
}

// concerns reports whether t has r's payee and account.
func (r Rule) concerns(t ledger.Transaction) bool {
	return (r.payee == nil || r.payee.MatchString(t.Payee)) && (r.Account == "" || r.Account == t.Account.Name)
}

// Matches reports whether t meets every condition of r.
func (r Rule) Matches(t ledger.Transaction) bool {
	if !r.concerns(t) {
		return false
	}
	if r.Type == "debit" && t.Amount >= 0 || r.Type == "credit" && t.Amount <= 0 {
		return false
	}
	if len(r.Days) == 2 && (t.Date.Day() < r.Days[0] || t.Date.Day() > r.Days[1]) {
		return false
	}
	if !r.From.IsZero() && t.Date.Before(r.From) {
		return false
	}
	a := math.Abs(t.Amount)
	return a >= r.Min && (r.Max == 0 || a <= r.Max)
}

// Key identifies the rule by its conditions and category; it changes when the rule does. An
// empty day window and a missing start date are left out; neither the state nor whether it is
// broad is part of the key.
func (r Rule) Key() string {
	days := ""
	if len(r.Days) != 0 {
		days = fmt.Sprintf(" days=%v", r.Days)
	}
	from := ""
	if !r.From.IsZero() {
		from = " from=" + day.Format(r.From)
	}
	return fmt.Sprintf("payee=%q account=%q type=%q min=%v max=%v%s%s category=%q", r.Payee, r.Account, r.Type, r.Min, r.Max, days, from, r.Category)
}

// Name is how the report shows the rule: its payee pattern without a leading (?i), or its
// account when it has no payee.
func (r Rule) Name() string { return ruleName(r.Payee, r.Account) }

// KeyName is the name of the rule a Key identifies; ok is false when key isn't a rule's.
func KeyName(key string) (string, bool) {
	payee, rest, ok := quoted(key, "payee=")
	if !ok {
		return "", false
	}
	account, _, ok := quoted(rest, " account=")
	if !ok {
		return "", false
	}
	return ruleName(payee, account), true
}

// ruleName names a rule by its payee pattern and account.
func ruleName(payee, account string) string {
	if payee == "" {
		return "account " + account
	}
	return strings.TrimPrefix(payee, "(?i)")
}

// quoted is the Go-quoted string after prefix at the start of s, and what follows it.
func quoted(s, prefix string) (value, rest string, ok bool) {
	s, ok = strings.CutPrefix(s, prefix)
	if !ok {
		return "", "", false
	}
	q, err := strconv.QuotedPrefix(s)
	if err != nil {
		return "", "", false
	}
	value, err = strconv.Unquote(q)
	return value, s[len(q):], err == nil
}

// CategoryID is the PocketSmith category the rule gives.
func (r Rule) CategoryID() ledger.CategoryID { return r.id }

// Match returns the first rule that isn't rejected and that t meets.
func (rs Rules) Match(t ledger.Transaction) (Rule, bool) {
	for _, r := range rs {
		if r.State != Rejected && r.Matches(t) {
			return r, true
		}
	}
	return Rule{}, false
}

// Covers reports whether a rule in any state covers t: meets every condition but the start date.
func (rs Rules) Covers(t ledger.Transaction) bool {
	return slices.ContainsFunc(rs, func(r Rule) bool {
		r.From = time.Time{}
		return r.Matches(t)
	})
}

// Names reports whether a rule in any state names t's payee, one that isn't broad.
func (rs Rules) Names(t ledger.Transaction) bool {
	return slices.ContainsFunc(rs, func(r Rule) bool {
		return !r.Broad && r.payee != nil && r.concerns(t)
	})
}

// Decide is the rules layer's decision for t.
func (rs Rules) Decide(t ledger.Transaction) (decide.Decision, bool) {
	r, ok := rs.Match(t)
	if !ok {
		return decide.Decision{}, false
	}
	return decide.Decision{Category: r.id, Label: Label, Source: r.Key(), Reason: categorize.Reason{Why: categorize.ByRule, Rule: r.Name()}, Tentative: r.State == Tentative}, true
}

// Stats is how a rule's decisions compare with the user's categorizations.
type Stats struct {
	Rule     Rule
	Matches  int
	Agree    int
	Disagree []ledger.Transaction
}

// Replay compares each of the user's categorizations in txs with the first rule that isn't
// rejected and that matches it, returning one entry per rule that matched any, in rule order.
func (rs Rules) Replay(txs []ledger.Transaction) []Stats {
	stats := make([]Stats, len(rs))
	for i, r := range rs {
		stats[i].Rule = r
	}
	for _, t := range txs {
		if !t.UserDecided() {
			continue
		}
		for i, r := range rs {
			if r.State == Rejected || !r.Matches(t) {
				continue
			}
			stats[i].Matches++
			if r.id == t.State.Category {
				stats[i].Agree++
			} else {
				stats[i].Disagree = append(stats[i].Disagree, t)
			}
			break
		}
	}
	var out []Stats
	for _, s := range stats {
		if s.Matches > 0 {
			out = append(out, s)
		}
	}
	return out
}
