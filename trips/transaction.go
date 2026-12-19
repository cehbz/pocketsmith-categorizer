package trips

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/cehbz/pocketsmith-categorizer/learn"
	"github.com/cehbz/pocketsmith-categorizer/ledger"
)

// Transaction is a ledger transaction with its card details and the state the run's other
// layers leave it in.
type Transaction struct {
	ledger.Transaction
	Details Details      // zero when no record matched
	Home    ledger.State // its state once the other layers have decided
	Receipt time.Time    // the moment its receipt gives; zero when it has none
}

// Charge reports whether t is spending: a debit that isn't a transfer.
func (t Transaction) Charge() bool { return t.Amount < 0 && !t.Transfer }

// Credit reports whether t is money back: a credit that isn't a transfer.
func (t Transaction) Credit() bool { return t.Amount > 0 && !t.Transfer }

// Merchant is who t paid or was paid by: the record's merchant name, else the key of the
// payee without its numbers, else the payee's key, else the payee.
func (t Transaction) Merchant() string {
	if t.Details.Merchant != "" {
		return strings.ToUpper(t.Details.Merchant)
	}
	if k := learn.PayeeKey(withoutNumbers(t.Payee)); k != "" {
		return k
	}
	if k := learn.PayeeKey(t.Payee); k != "" {
		return k
	}
	return t.Payee
}

// marketplaceCode is the merchant category code of online marketplaces.
const marketplaceCode = "5262"

// onlineRetailer reports whether t's merchant sells goods only online: its code or its issuer
// says it is a marketplace, or its merchant or payee begins with one of names.
func (t Transaction) onlineRetailer(names []string) bool {
	return t.Details.Online || t.Details.Code == marketplaceCode || begins(t.Merchant(), names) || begins(payeeText(t.Payee), names)
}

// digitalService reports whether t's merchant code is a digital one.
func (t Transaction) digitalService() bool { return t.Details.Code != "" && digital(t.Details.Code) }

// withoutNumbers is payee less its tokens with three or more digits, which keeps a terminal id
// or ticket number (`xx20000Q9C7777 ALPHA PLAZA`) out of it and names like 7-ELEVEN and 12GO
// in it.
func withoutNumbers(payee string) string {
	return strings.Join(slices.DeleteFunc(strings.Fields(payee), func(w string) bool { return countDigits(w) >= 3 }), " ")
}

// countDigits is the number of digits in w.
func countDigits(w string) int {
	n := 0
	for _, r := range w {
		if unicode.IsDigit(r) {
			n++
		}
	}
	return n
}

// closeShare is how far apart two amounts may be, as a share of the earlier one, and still be
// close: a refund's and its charge's, a subscription's and its last month's.
const closeShare = 0.03

// near reports whether amount a is within closeShare of b.
func near(a, b float64) bool { return math.Abs(math.Abs(a)-math.Abs(b)) <= closeShare*math.Abs(b) }

func byDate(a, b Transaction) int {
	if c := a.Date.Compare(b.Date); c != 0 {
		return c
	}
	return cmp.Compare(a.ID, b.ID)
}
