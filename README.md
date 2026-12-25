# pocketsmith-categorizer

Categorizes my PocketSmith transactions every day and sends me only the ones that need me.

## What

A Go command, `categorize`, that decides the categories of my PocketSmith transactions through layers: receipts read from merchants' mail, rules (some of which it learns from my own categorizations and amends when I override them), and trips, whose spending it moves into trip subcategories. It flags for review the transactions that need me, with a label for each reason, checks each month's income against an estimate, and emails me a report when a run has something new for me. A local page lists the transactions waiting for review, where one click says that a category is right or wrong. Every run is journaled and can be undone.

## Why

I want accurate categories without spending more than 10 to 15 minutes a week on them. That time should go to the transactions worth a second look (a wrong category, a mistake, something unusual or, rarely, fraud), and to the month's income. A correction I make in review should teach the categorizer instead of having to be made again.

## How

A run reads my transactions through my [PocketSmith client](https://github.com/cehbz/pocketsmith), asks its layers about each one in priority order, and applies the changes directly, recording each in a journal first so `categorize undo` can reverse a run. Receipts come from the Gmail API and are matched to card charges by amount and date at least total cost (Hungarian assignment, [cehbz/munkres](https://github.com/cehbz/munkres)), converting at ECB reference rates from the Frankfurter API, kept locally between runs. Trips are inferred from Google Calendar's flights and stays and from where the card was used, which comes from Plaid's merchant names, merchant category codes and in-person flag. Config, rules and the trip list are TOML files I edit and the categorizer revises; secrets are 1Password references or owner-only files, so the daily run needs no prompt. A launchd agent runs `categorize run -notify` every morning, and the report reaches my inbox as an inserted message rather than a sent one, with a link to the review page, which a second agent serves to this machine only at `http://localhost:8791/`. The page reads PocketSmith each time it is opened and writes my answers there. What it asks about each transaction is worded in [review/questions.md](review/questions.md), and the report's reasons in [report/phrases.md](report/phrases.md). A commit-msg hook refuses commits that would publish words from my real payees. The tests are offline. The domain model is in [DESIGN.md](DESIGN.md).

## How it differs

PocketSmith has its own category rules and guesses a category when it imports a transaction. I spent too much time correcting those categories by hand, and I was rightly afraid that errors were creeping in. This goes by merchants' receipts, card records and my calendar as well as the payee, turns my corrections into rules, and flags the transactions that need me so that a doubtful category doesn't pass unnoticed. I knew of no other tool for this and didn't really look for one.

## What it doesn't do

It never creates, splits or deletes a transaction, and it doesn't override a category I chose: it re-decides only transactions needing review and its own within the lookback, and otherwise suggests a change once. It reads two merchants' mail, each through its own reader. It doesn't read booking confirmations, so a booking paid outside its trip's dates waits until I give it the trip's label. There is no dry-run flag and no interface for editing trips besides the file.

## More

- Commands: `categorize run [-notify]`, `categorize page` (the review page), `categorize replay [-days N]`, `categorize undo [run-id]`, `categorize auth` (Google consent), `categorize leak-check <message-file>`; one-offs `cleanup` and `translate`
- Install the binary, commit-msg hook and both agents: `scripts/install-agent.sh`
- Configuration templates: [config.example.toml](config.example.toml), [rules.example.toml](rules.example.toml)
- Exchange-rate and posting-window measurements: [research.md](research.md)
- Backlog: [TODO.md](TODO.md)
- Tests: `go test ./...`
