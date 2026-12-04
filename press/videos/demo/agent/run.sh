#!/usr/bin/env bash
# Starts the guided-review agent: ./run.sh <first PR> <second PR> <third PR>  (the stack's numbers from the seed output)
set -euo pipefail
cd "$(dirname "$0")"
root=$(git rev-parse --show-toplevel)
R=gitura-app/trailhead
demo=${GITURA_DEMO_HOME:-$HOME/.local/share/gitura-demo}
printf '{"mcpServers": {"gitura": {"command": "env", "args": ["XDG_RUNTIME_DIR=%s/run", "%s/gitura-server", "mcp"]}}}\n' "$demo" "$demo" > mcp.json
read -r -d '' PROMPT <<EOF || true
The reviewer wants a guided review in gitura of the stacked pull requests $R#$1, #$2 and #$3 (each targets the branch of the one before it). Read them with gh, then plan and start the tour yourself, following the skill: stops in merge order, one per PR, each with notes, the lines to look at and the questions a reviewer should ask. Title it "Offline trips stack". Questions render as plain text, so no backticks in them.

Then loop on wait_for_events (timeout_seconds 60). When a user_message arrives, read the code it is about with gh, then answer with send_message on the same stop_id: two or three plain sentences, at most 45 words, naming the function and what to change. Ignore verdict events. After you have sent that first answer, stop and exit. If no question arrives within 20 minutes, exit.
EOF
exec claude -p "$PROMPT" --mcp-config mcp.json --strict-mcp-config \
  --append-system-prompt-file "$root/skills/gitura-guided-review/SKILL.md" \
  --allowedTools 'mcp__gitura__*' 'Bash(gh pr view:*)' 'Bash(gh pr diff:*)' "Bash(gh api repos/$R/*)" \
  --output-format stream-json --verbose
