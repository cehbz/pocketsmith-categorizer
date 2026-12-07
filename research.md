# Research

## Exchange-rate source

Fit against three Grab statements of two accounts (May–Oct 2026; 509 trips, 508 with a nonzero total) and 1,007 card charges: greedy matching, 5% cap, posting lag 0–3 days in the ledger time zone (US Eastern), rate taken on the payment's ledger date (latest rate on or before it).

| Source | Matched | Median abs error | p95 | Signed median | Within 1% | Within 2% |
|---|---|---|---|---|---|---|
| ECB via Frankfurter | 478 | 0.36% | 1.06% | +0.33% | 451 | 470 |
| Yahoo `THB=X` chart | 481 | 0.31% | 0.97% | +0.29% | 457 | 476 |
| Wise rate history | 480 | 0.34% | 0.95% | +0.31% | 459 | 474 |

- The sources fit equally well. Charges run about 0.3% above the reference rate.
- Frankfurter is documented and keyless: `https://api.frankfurter.dev/v1/{start}..{end}?from=USD&to=THB`, business days only (2026-04-24 is followed by 2026-04-27). Yahoo's chart endpoint is unofficial. Wise's `wise.com/rates/history+live` is undocumented and returns 400 for `unit=day` with `length` 90 or more; `unit=month&length=7` works.
- A 2% tolerance keeps 470 of the 478 pairs found under the 5% cap.

## Rate drift

Yahoo `THB=X` daily closes, 1,300 trading days to 2026-11-04: absolute change in USD/THB over a span.

| Trading days | Median | p95 | p99 | Max |
|---|---|---|---|---|
| 1 | 0.31% | 1.02% | 1.49% | 2.61% |
| 3 | 0.55% | 1.67% | 2.37% | 3.96% |
| 5 | 0.74% | 2.12% | 3.08% | 4.87% |
| 10 | 1.06% | 3.14% | 4.26% | 6.24% |
| 20 | 1.56% | 4.76% | 6.03% | 8.48% |

- Against the 2% tolerance, a rate a day or two old matches nearly as well as the day's; a week old, about 5% of days drift past it.

## Posting window

ECB rates, 2% tolerance, greedy matching:

| Ledger date zone | Lag window | Matched | At lag 0 |
|---|---|---|---|
| America/New_York | 0..3 | 470 | 389 |
| America/New_York | -1..3 | 470 | 381 |
| America/Los_Angeles | 0..3 | 476 | 237 |
| UTC | 0..3 | 423 | 340 |

- The ledger zone with a 0..3 day lag concentrates pairs at lag 0. Allowing -1, or shifting zones west, swaps pairs among small rides with the same fare rather than matching more payments.

E-receipts, least-cost matching (295 priced Grab receipts, 318 Grab charges, 2026-10-26 to 2026-12-06):

- A 0..3 day window pays 274 receipts; -1..3, an early day costing as much as a late one, pays 284 (11 more, 1 fewer) and reassigns 24 among charges with the same fare.
- 5 of the 11 are ride receipts sent within 1.5 hours after New York midnight, their charge dated at booking on the day before; 4 are tip-sized receipts paired with interchangeable same-fare charges.
- With an early day cheaper than a same-day one, 54 of 284 pairs fall at -1 and 96 receipts are reassigned, against 17 and 24 at equal cost.

E-receipt coverage (Grab, 2026-10-26 to 2026-12-06, window -1..3):

- 34 of 318 charges have no receipt and 11 of 295 receipts pay no charge. 20 of the 34 are dated in the first five days, and 3 are a few cents.
- 7 of the 11 unpaid receipts have an unpaid charge of the same fare 2 to 7 days before them; 4 have none of their fare within -7..+14 days.

## Statements

- Two statements of one account overlap on 2026-06-11 and share 2 bookings.
- One trip has a ฿0 total (a promo ride) and puts no charge on the card.
- 14 of 509 trips print the service label off the amount line ("Standard" above it, "(JustGrab)" below).
- 64 trips wrap the booking ID: "A-" on the trip's first line, the rest on a later line.

## Statement amounts and card charges

Checked against the Grab app's per-order payment breakdown for two GrabMart orders.

- A statement amount is the order total after fees and coupons, before coins. The card is charged the statement amount less any coins redeemed; an order paid partly in coins matches no charge within the 2% tolerance.
- A tip is a separate card charge. The app's card total for an order includes it; the statement and the order's own charge don't.
- Unclaimed charges after order matching (May–Oct 2026, 536): 331 within 2% of ฿60, 110 of ฿50, 52 of ฿20, 43 other. Per month the ฿60 count tracks both accounts' rides, ฿50 one account's deliveries and ฿20 the other's, each within a few, so a tip's amount gives its kind without assigning it to an order.
