#!/usr/bin/env bash
# Holds the deploy's silence matcher to a label the alert rules file gives its shared rules.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
QUIET="$REPO_ROOT/scripts/alert-quiet-period.sh"
RULES_FILE="$REPO_ROOT/deploy/grafana/provisioning/alerting/alert-rules.yml"

echo "alert-quiet-period:"

label="$(sed -n 's/^QUIET_LABEL=//p' "$QUIET")"
value="$(sed -n 's/^QUIET_VALUE=//p' "$QUIET")"
silenced="$(
  python3 - "$RULES_FILE" "$label" "$value" <<'PY'
import sys, yaml

with open(sys.argv[1], encoding="utf-8") as fh:
    doc = yaml.safe_load(fh)
rules = [r for g in doc.get("groups", []) for r in g.get("rules", [])]
print(sum(1 for r in rules if r.get("labels", {}).get(sys.argv[2]) == sys.argv[3]))
PY
)"
if [[ -n "$label" && "${silenced:-0}" -gt 0 ]]; then
  printf '  ok   the silence holds back %s rules the rules file declares shared\n' "$silenced"
  exit 0
fi
printf '  FAIL the silence matches %s=%s, which no rule in alert-rules.yml carries\n' "$label" "$value" >&2
exit 1
