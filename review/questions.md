# What the review page asks

One line for each reason a transaction is in review: the reason, a colon and the question. `{evidence}` stands for what is missing, such as "no Grab receipt", `{trip}` for the trip's name, and `{limit}` for the amount always looked at, `large` in `config.toml`. A change shows once `scripts/install-agent.sh` has run.

- no evidence: What was this? There is {evidence} to say.
- attention-undecided: What was this? The category is PocketSmith's guess.
- attention-new-payee: Do you know this payee? It is new.
- attention-large: Is the amount right? It is more than usual.
- always large: Is the amount right? It is {limit} or more.
- attention-duplicate: Were you charged twice? The same amount was charged within three days.
- attention-card-record: Is this the payee? The card's record names another.
- attention-monthly-income: Is this your monthly income?
- attention-income-mismatch: Is any income missing? The month's is off the estimate.
- booking: Which trip is this booking for?
- on a trip: Was this for {trip}?
- on a trip in doubt: Was this for {trip}, or at home?
- at home in doubt: Was this at home, or on a trip?
