#!/bin/sh
# Builds categorize into ~/.local/bin, installs its leak check as this clone's commit-msg hook
# and loads its two agents: the daily run, with notices on, and the review page.
set -eu
cd "$(dirname "$0")/.."
label=com.cehbz.pocketsmith-categorizer
go build -o "$HOME/.local/bin/categorize" ./cmd/categorize
ln -sf ../../scripts/commit-msg "$(git rev-parse --git-common-dir)/hooks/commit-msg"
mkdir -p "$HOME/.local/state/pocketsmith-categorizer"
for job in "$label" "$label.page"; do
    plist="$HOME/Library/LaunchAgents/$job.plist"
    sed "s#__HOME__#$HOME#g" "launchd/$job.plist" > "$plist"
    launchctl bootout "gui/$(id -u)/$job" 2>/dev/null || true
    while launchctl print "gui/$(id -u)/$job" >/dev/null 2>&1; do sleep 0.2; done
    launchctl bootstrap "gui/$(id -u)" "$plist"
done
echo "loaded $label; run it now with: launchctl kickstart gui/$(id -u)/$label"
echo "reading the ledger, so Little Snitch asks about the new build now rather than at 4am"
"$HOME/.local/bin/categorize" replay -days 1 >/dev/null
echo "the review page is http://localhost:8791/"
