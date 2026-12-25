# How the report says why a transaction needs review

One line for each reason: the reason, a colon and the phrase. `{limit}` stands for the amount always looked at, `large` in `config.toml`. A change shows once `scripts/install-agent.sh` has run.

- attention-new-payee: new payee
- attention-large: larger than usual
- always large: {limit} or more
- attention-duplicate: possible duplicate
- attention-undecided: no category decided
- attention-monthly-income: monthly income
- attention-income-mismatch: income off the estimate
- attention-card-record: card record shares no word with the payee
- attention-trip: placed on a trip
- attention-trip-unsure: trip placement in doubt
