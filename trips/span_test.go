package trips

import (
	"slices"
	"testing"
	"time"

	"github.com/cehbz/pocketsmith-categorizer/ledger"
)

// homeZone is home's time zone, 13 hours ahead of US Eastern summer time: a ledger date
// starts at 13:00 at home.
var homeZone = time.FixedZone("Home", 9*60*60)

// clock is a moment at home, `2026-10-30 21:00`.
func clock(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, homeZone)
	if err != nil {
		panic(err)
	}
	return t
}

func between(from, to string) Span { return Span{From: clock(from), To: clock(to)} }

func moment(s string) Span { return between(s, s) }

// zoned are settings with home's time zone.
func zoned() Settings {
	s := settings
	s.Home.Zone, s.Home.Airports = homeZone, []string{"HMT"}
	return s
}

// authorized is t with a record the issuer authorized on d at the moment made, “ for none.
func authorized(t Transaction, d, made string) Transaction {
	t.Details.Authorized = date(d)
	if made != "" {
		t.Details.Made = clock(made)
	}
	return t
}

// receipted is t with a receipt giving the moment paid.
func receipted(t Transaction, paid string) Transaction {
	t.Receipt = clock(paid)
	return t
}

func wantMade(t *testing.T, what string, c Transaction, want Span) {
	t.Helper()
	if got := c.Made(zoned()); !got.From.Equal(want.From) || !got.To.Equal(want.To) {
		t.Errorf("%s: made %v to %v, want %v to %v", what, got.From.In(homeZone), got.To.In(homeZone), want.From, want.To)
	}
}

func TestAChargeWasMadeWhenItsReceiptSaysElseWhenItsCardRecordSays(t *testing.T) {
	pending(t)
	cafe := txn(1, "2026-10-10", -8, "CAFE", "5812", ledger.State{})
	wantMade(t, "card record", authorized(cafe, "2026-10-10", "2026-10-11 09:30"), moment("2026-10-11 09:30"))
	wantMade(t, "receipt and card record", receipted(authorized(cafe, "2026-10-10", "2026-10-11 09:30"), "2026-10-11 08:15"), moment("2026-10-11 08:15"))
}

func TestAChargeWithNoTimeWasMadeOnItsLedgerDateByTheIssuersClock(t *testing.T) {
	pending(t)
	cafe := txn(1, "2026-10-10", -8, "CAFE", "5812", ledger.State{})
	wantMade(t, "no card record", cafe, between("2026-10-10 13:00", "2026-10-11 13:00"))
	wantMade(t, "a card record without a time", authorized(cafe, "2026-10-10", ""), between("2026-10-10 13:00", "2026-10-10 23:00"))
	winter := txn(2, "2026-12-10", -8, "CAFE", "5812", ledger.State{})
	wantMade(t, "in US winter time", winter, between("2026-12-10 14:00", "2026-12-11 14:00"))
}

func TestACardRecordsTimeThatCantBeTheChargesIsntUsed(t *testing.T) {
	pending(t)
	day := between("2026-10-10 13:00", "2026-10-11 13:00")
	cafe := txn(1, "2026-10-10", -8, "CAFE", "5812", ledger.State{})
	wantMade(t, "authorized on another date", authorized(cafe, "2026-10-12", "2026-10-13 09:30"), day)
	wantMade(t, "authorized on another date without a time", authorized(cafe, "2026-10-12", ""), day)
	wantMade(t, "paid in person in the small hours at home", authorized(cafe, "2026-10-10", "2026-10-11 02:30"), day)
	grab := txn(2, "2026-10-10", -2, "GRAB", "4121", ledger.State{})
	wantMade(t, "an everywhere merchant's", authorized(grab, "2026-10-10", "2026-10-10 20:00"), day)
	wantMade(t, "an everywhere merchant's without a time", authorized(grab, "2026-10-10", ""), day)
	shop := online(3, "2026-10-10", -8, "SHOP", "5999", ledger.State{})
	wantMade(t, "paid online in the small hours at home", authorized(shop, "2026-10-10", "2026-10-11 02:30"), moment("2026-10-11 02:30"))
}

// flight is a timed flight, its moments at home.
func flight(title, from, to string) Event {
	f, u := clock(from), clock(to)
	return Event{Title: title, Start: date(from[:10]), End: date(to[:10]), Span: Span{From: f, To: u}}
}

// flights are trip-abroad's: out at 09:00 on its first day, home at 20:00 on its last.
func flights() []Event {
	return []Event{flight("HMT-FAR ZZ103", "2026-10-05 09:00", "2026-10-05 15:00"), flight("FAR-HMT ZZ104", "2026-10-30 14:00", "2026-10-30 20:00")}
}

func wantAway(t *testing.T, what string, calendar []Event, want Span) {
	t.Helper()
	if got := abroad.Away(calendar, zoned().Home); !got.From.Equal(want.From) || !got.To.Equal(want.To) {
		t.Errorf("%s: away %v to %v, want %v to %v", what, got.From.In(homeZone), got.To.In(homeZone), want.From, want.To)
	}
}

func TestATripLeavesAndReturnsWithItsFlights(t *testing.T) {
	pending(t)
	onward := flight("FAR-BIG ZZ200", "2026-10-05 17:00", "2026-10-05 19:00")
	wantAway(t, "flights out and home", append(flights(), onward), between("2026-10-05 09:00", "2026-10-30 20:00"))
	wantAway(t, "each flight twice", append(flights(), flights()...), between("2026-10-05 09:00", "2026-10-30 20:00"))
	titled := flight("Flight to Hometown (ZZ 102)", "2026-10-30 14:00", "2026-10-30 21:00")
	wantAway(t, "a flight home titled with its city", []Event{titled}, between("2026-10-05 00:00", "2026-10-30 21:00"))
}

func TestATripWithoutFlightsOnItsEndsIsAwayForItsWholeDays(t *testing.T) {
	pending(t)
	whole := between("2026-10-05 00:00", "2026-10-31 00:00")
	wantAway(t, "no calendar", nil, whole)
	wantAway(t, "flights on other days", []Event{flight("HMT-FAR ZZ103", "2026-10-06 09:00", "2026-10-06 15:00"), flight("FAR-HMT ZZ104", "2026-10-29 14:00", "2026-10-29 20:00")}, whole)
	wantAway(t, "an all-day flight", []Event{{Title: "HMT-FAR ZZ103", Start: date("2026-10-05"), End: date("2026-10-06"), AllDay: true}}, whole)
}

// flying places on list with home's time zone and trip-abroad's flights.
func flying(list ...Trip) Placer {
	pl := placer(list...)
	pl.Settings, pl.Calendar = zoned(), flights()
	return pl
}

var (
	ate  = ledger.State{Category: 5}
	rode = ledger.State{Category: 6}
)

func onAbroad(category ledger.CategoryID) ledger.State {
	return ledger.State{Category: category, Labels: []string{Label, "trip-abroad"}}
}

func TestAChargeMadeBeforeLeavingOrAfterReturningStaysHomeThoughDatedOnTheTrip(t *testing.T) {
	pending(t)
	p := flying(abroad).Place([]Transaction{
		authorized(txn(1, "2026-10-30", -8, "NEW CAFE", "5812", ate), "2026-10-30", "2026-10-31 09:00"),
		receipted(txn(2, "2026-10-30", -2, "GRAB", "4121", rode), "2026-10-30 20:40"),
		receipted(txn(3, "2026-10-05", -2, "GRAB", "4121", rode), "2026-10-05 08:00"),
		receipted(txn(4, "2026-10-29", -2, "GRAB", "4121", rode), "2026-10-30 11:00"),
	})
	for _, id := range []int64{1, 2, 3} {
		notPlaced(t, p, id)
		if len(p.Reasons[id]) > 0 {
			t.Errorf("transaction %d: reasons %v, want none", id, p.Reasons[id])
		}
	}
	wantState(t, p, 4, onAbroad(101))
}

func TestAChargeMadeAfterLeavingIsOnTheTripThoughDatedTheDayBefore(t *testing.T) {
	pending(t)
	p := flying(abroad).Place([]Transaction{authorized(txn(1, "2026-10-04", -5, "AIRPORT CAFE", "5812", ate), "2026-10-04", "2026-10-05 09:10")})
	wantState(t, p, 1, onAbroad(103))
	if want := PlacedPrefix(1) + abroad.Version(); p.Keys[1] != want || !slices.Equal(p.Reasons[1], []string{Placed}) {
		t.Errorf("key %q, reasons %v; want %q, placed", p.Keys[1], p.Reasons[1], want)
	}
}

func TestATravelDayChargeIsSettledByItsPlaceAndIsInDoubtWithoutOne(t *testing.T) {
	pending(t)
	cafe := homeCafe()[:3] // settled at home before the trip
	p := flying(abroad).Place(append(cafe,
		txn(1, "2026-10-30", -8, "NEW CAFE", "5812", ate),
		txn(4, "2026-10-30", -9, "HOMECAFE", "5812", ate),
		txn(5, "2026-10-30", -3, "SNACKS HOMETOWN", "5812", ate),
	))
	wantState(t, p, 1, onAbroad(103))
	for _, id := range []int64{4, 5} {
		notPlaced(t, p, id)
		if len(p.Reasons[id]) > 0 {
			t.Errorf("transaction %d: reasons %v, want none", id, p.Reasons[id])
		}
	}
	p = flying(abroad).Place([]Transaction{txn(2, "2026-10-30", -2, "GRAB", "4121", rode)})
	notPlaced(t, p, 2)
	if !slices.Equal(p.Reasons[2], []string{Unsure}) {
		t.Errorf("Grab's reasons = %v, want unsure", p.Reasons[2])
	}
}

func TestAChargeDatedOffTheTripThatMayHaveBeenMadeOnItStaysHomeWithoutDoubt(t *testing.T) {
	pending(t)
	// the ledger's Oct 4 runs to 13:00 at home on Oct 5, four hours into the trip
	p := flying(abroad).Place([]Transaction{
		txn(1, "2026-10-04", -5, "NEW CAFE", "5812", ate), txn(2, "2026-10-04", -2, "GRAB", "4121", rode),
		receipted(txn(3, "2026-10-04", -2, "GRAB", "4121", rode), "2026-10-05 10:00"),
	})
	notPlaced(t, p, 1)
	notPlaced(t, p, 2)
	wantState(t, p, 3, onAbroad(101))
	if len(p.Reasons[1])+len(p.Reasons[2]) > 0 {
		t.Errorf("reasons = %v, want none for the charges dated before the trip", p.Reasons)
	}
}

func TestAHomeChargeThatMayHaveBeenMadeBeforeLeavingOrAfterReturningShowsNoOneHome(t *testing.T) {
	pending(t)
	grab := receipted(txn(2, "2026-10-12", -2, "GRAB", "4121", rode), "2026-10-12 19:00")
	for what, atHome := range map[string]Transaction{
		"after returning":       authorized(txn(1, "2026-10-30", -20, "GYM HOMETOWN", "7997", ate), "2026-10-30", "2026-10-31 11:00"),
		"on the day, some time": txn(1, "2026-10-30", -20, "GYM HOMETOWN", "7997", ate),
	} {
		p := flying(abroad).Place([]Transaction{atHome, grab})
		notPlaced(t, p, 1)
		if c, ok := placed(p, 2); !ok || !c.After.Equal(onAbroad(101)) {
			t.Errorf("home charge %s: Grab mid-trip %+v, %v; want it on the trip", what, c, ok)
		}
	}
	during := authorized(txn(1, "2026-10-12", -20, "GYM HOMETOWN", "7997", ate), "2026-10-12", "2026-10-13 11:00")
	p := flying(abroad).Place([]Transaction{during, grab})
	notPlaced(t, p, 2)
	if !slices.Equal(p.Reasons[2], []string{Unsure}) {
		t.Errorf("home charge during the trip: Grab's reasons %v, want unsure", p.Reasons[2])
	}
}

func TestABookingIsPlacedByItsLedgerDateWhateverItsTime(t *testing.T) {
	pending(t)
	p := flying(abroad).Place([]Transaction{
		authorized(txn(1, "2026-10-30", -100, "HOTEL", "7011", ledger.State{Category: 7}), "2026-10-30", "2026-10-31 09:00"),
		txn(2, "2026-10-30", -90, "INN", "7011", ledger.State{Category: 7}),
		authorized(txn(3, "2026-10-04", -80, "LODGE", "7011", ledger.State{Category: 7}), "2026-10-04", "2026-10-05 10:00"),
		receipted(txn(4, "2026-10-30", -2, "GRAB", "4121", rode), "2026-10-31 09:00"),
	})
	wantState(t, p, 1, onAbroad(102))
	wantState(t, p, 2, onAbroad(102))
	wantState(t, p, 3, ledger.State{Category: 102, Labels: []string{Label, Booking}})
	notPlaced(t, p, 4) // not a booking: after the flight home
	for _, id := range []int64{1, 2} {
		if !slices.Equal(p.Reasons[id], []string{Placed}) {
			t.Errorf("transaction %d: reasons %v, want placed, not unsure", id, p.Reasons[id])
		}
	}
}

func TestASubscriptionAndAStayHomeBillOnATravelDayStayHomeWithoutDoubt(t *testing.T) {
	pending(t)
	pl := flying(abroad)
	pl.Settings.StayHome, pl.Settings.HomePayees = []ledger.CategoryID{30}, []string{"PLAN CO MONTHLY"}
	p := pl.Place([]Transaction{
		online(1, "2026-08-31", -9.99, "STREAM", "5999", ate), online(2, "2026-09-30", -9.99, "STREAM", "5999", ate), online(3, "2026-10-30", -9.99, "STREAM", "5999", ate),
		online(4, "2026-10-30", -40, "TELCO", "4900", ledger.State{Category: 30}),
		online(5, "2026-10-30", -35, "PLAN CO MONTHLY", "4722", ate),
		txn(6, "2026-10-30", -2, "GRAB", "4121", rode),
	})
	for _, id := range []int64{3, 4, 5} {
		notPlaced(t, p, id)
		if len(p.Reasons[id]) > 0 {
			t.Errorf("transaction %d: reasons %v, want none", id, p.Reasons[id])
		}
	}
	if !slices.Equal(p.Reasons[6], []string{Unsure}) {
		t.Errorf("Grab on the travel day: reasons %v, want unsure", p.Reasons[6])
	}
}

func TestAnOnlineRetailersChargeStaysHomeOnATripUnlessTheUserLabelledIt(t *testing.T) {
	pending(t)
	marketplace := txn(1, "2026-10-10", -35, "SHOPMALL", "5262", ate) // marked paid in person
	sure := online(2, "2026-10-11", -12, "CRAFTSHOP", "5999", ate)
	sure.Details.Online = true
	named := txn(3, "2026-10-12", -50, "BIGSHOP ORDERS*1A2B", "5942", ate)
	byRecord := paidVia(4, "2026-10-12", -51, "GATEWAY *9Z", "Bigshop", "5942")
	earlier := txn(5, "2026-10-13", -36, "SHOPMALL", "5262", onAbroad(104)) // placed by an earlier run
	mine := txn(6, "2026-10-14", -37, "SHOPMALL", "5262", ledger.State{Category: 104, Labels: []string{"trip-abroad"}})
	other := txn(7, "2026-10-14", -8, "CAFE BIGSHOP", "5812", ate) // named for it, not it
	pl := placer(abroad)
	pl.Settings.Online = []string{"BIGSHOP"}
	pl.Origins = map[int64]ledger.State{5: {Category: 9}}
	p := pl.Place([]Transaction{marketplace, sure, named, byRecord, earlier, mine, other})
	for _, id := range []int64{1, 2, 3, 4} {
		notPlaced(t, p, id)
	}
	wantState(t, p, 5, ledger.State{Category: 9})
	unchanged(t, p, 6)
	wantState(t, p, 7, onAbroad(103))
}

func TestADigitalServicesChargeStaysHomeOnATrip(t *testing.T) {
	pending(t)
	p := placer(abroad).Place([]Transaction{
		txn(1, "2026-10-10", -199, "SOFTWARE CO YEARLY", "5817", ate), online(2, "2026-10-10", -5, "CHAT APP", "4814", ate),
		online(3, "2026-10-10", -20, "TRAIN TICKETS", "", ate),
	})
	notPlaced(t, p, 1)
	notPlaced(t, p, 2)
	wantState(t, p, 3, onAbroad(103)) // no code isn't a digital one
	if len(p.Reasons[1])+len(p.Reasons[2]) > 0 {
		t.Errorf("reasons = %v, want none for the services", p.Reasons)
	}
}

func TestAnOnlineRetailersChargeIsNeverAtAPlace(t *testing.T) {
	pending(t)
	s := locals
	s.Online = []string{"BIGSHOP"}
	txs := []Transaction{inStore(1, "2026-03-10", -10, "SHOPMALL", "5262"), inStore(2, "2026-03-10", -11, "BIGSHOP", "5942"), inStore(3, "2026-03-10", -12, "BOOKS FARCITY", "5942")}
	p := NewPlaces(txs, s)
	for _, c := range txs[:2] {
		if pl, ok := p.At(c); ok {
			t.Errorf("%s is at place %q, want none", c.Payee, pl)
		}
	}
	if _, ok := p.At(txs[2]); !ok {
		t.Error("a bookshop isn't at a place")
	}
}

func TestASubscriptionStaysRecurringWhenTheIssuerRenamesItsMerchant(t *testing.T) {
	pending(t)
	p := NewPlaces([]Transaction{
		paidVia(1, "2026-08-03", -11, "PHOTOS PRO MONTHLY", "Photos Pro Monthly", "7399"),
		paidVia(2, "2026-09-03", -11, "PHOTOS PRO MONTHLY", "Photos Pro Monthly", "7399"),
		paidVia(3, "2026-10-03", -11, "PHOTOS PRO MONTHLY", "Photos", "7399"),
		paidVia(4, "2026-11-03", -11, "PHOTOS.EXAMPLE", "Photos", "7399"), // and its payee after that
		paidVia(5, "2026-10-03", -11, "OTHER MONTHLY", "Other", "7399"),
	}, locals)
	for id := int64(1); id <= 4; id++ {
		if !p.Recurring(Transaction{Transaction: ledger.Transaction{ID: id}}) {
			t.Errorf("charge %d isn't recurring", id)
		}
	}
	if p.Recurring(Transaction{Transaction: ledger.Transaction{ID: 5}}) {
		t.Error("another merchant's single charge is recurring")
	}
}

func TestMatchGoesByTheDateTheIssuerAuthorizedACharge(t *testing.T) {
	pending(t)
	// two rides at one fare: each record posts on the other ride's later days
	txs := []ledger.Transaction{ltx(1, "2026-03-10", -2, "RIDE", "Card"), ltx(2, "2026-03-12", -2, "RIDE", "Card")}
	first, second := rec("first", "2026-03-13", 2, "RIDE", "First"), rec("second", "2026-03-12", 2, "RIDE", "Second")
	first.Authorized, first.Made = date("2026-03-10"), clock("2026-03-10 18:00")
	second.Authorized = date("2026-03-12")
	first.Online = true
	got := Match(txs, []Record{second, first})
	if got[1].Merchant != "First" || got[2].Merchant != "Second" {
		t.Fatalf("Match = %+v, want each ride its own record", got)
	}
	if d := got[1]; !d.Authorized.Equal(first.Authorized) || !d.Made.Equal(first.Made) || !d.Online {
		t.Errorf("details %+v, want the record's authorized date, moment and online marketplace", d)
	}
}
