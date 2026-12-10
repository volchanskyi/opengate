#!/usr/bin/env bash
# Holds the network drill workflow to its lease, its herd, its kernel reading and its alert.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
WORKFLOW="$REPO_ROOT/.github/workflows/network-drill.yml"

PASS=0
FAIL=0
FAILURES=()
pass() {
  PASS=$((PASS + 1))
  printf '  ok   %s\n' "$1"
}
fail() {
  FAIL=$((FAIL + 1))
  FAILURES+=("$1")
  printf '  FAIL %s\n' "$1" >&2
}
assert_eq() {
  local name="$1" want="$2" got="$3"
  if [ "$want" = "$got" ]; then pass "$name"; else fail "$name (want=[$want] got=[$got])"; fi
}
# jq 1.6 renders 17.700 as 17.7 and jq 1.7 keeps the literal, so comparisons are by value.
assert_num_eq() {
  local name="$1" want="$2" got="$3"
  if [ -n "$got" ] && awk -v a="$want" -v b="$got" 'BEGIN { exit !(a + 0 == b + 0) }'; then
    pass "$name"
  else
    fail "$name (want=[$want] got=[$got])"
  fi
}
assert_contains() {
  local name="$1" needle="$2" haystack="$3"
  if grep -qF -- "$needle" <<<"$haystack"; then pass "$name"; else fail "$name (missing [$needle])"; fi
}
assert_lacks() {
  local name="$1" needle="$2" haystack="$3"
  if grep -qF -- "$needle" <<<"$haystack"; then fail "$name (unexpected [$needle])"; else pass "$name"; fi
}

echo "== network-drill.yml: what the nightly may and may not declare =="

if [ -f "$WORKFLOW" ]; then
  wf="$(cat "$WORKFLOW")"
  # The drill's own job must not declare the staging environment: its required
  # reviewers would leave a scheduled run waiting for a human who never comes.
  drill_job="$(awk '/^  network-drill:/,/^  [a-z-]+:$/' "$WORKFLOW")"
  assert_lacks "the drill job declares no staging environment" "environment: staging" "$drill_job"
  publish_job="$(awk '/^  publish:/,/^  gate:$/' "$WORKFLOW")"
  assert_contains "the workflow has a publishing job" "name:" "$publish_job"
  assert_lacks "the publish job names no environment, so GitHub never holds it" \
    "environment:" "$publish_job"
  assert_contains "the nightly runs after the load test, on the same lease" "cron: '0 12 * * *'" "$wf"
  assert_contains "the drill takes the staging namespace before touching it" \
    "staging-lease.sh acquire" "$wf"
  assert_contains "the drill gives the namespace back on every path" \
    "staging-lease.sh release" "$wf"
  # The workflow spells the release and namespace as variables, so the literal text is matched.
  assert_contains "the machines enrol through the fully-qualified service name" \
    "\${RELEASE}-server.\${NAMESPACE}.svc.cluster.local:8080" "$wf"
  assert_contains "the drill resolves an agent binary rather than building one" \
    "build-image.yml" "$wf"
  assert_contains "every pod the drill created is removed whatever happened" "if: always()" "$wf"
else
  fail "missing workflow: $WORKFLOW"
fi

echo "== network-drill.yml: the herd, its verdict, and the machines it made =="

wf="$(cat "$WORKFLOW")"
assert_contains "the herd carries the drill's own name, not the load run's" \
  "-hostname-prefix=" "$wf"
assert_contains "the herd comes back after an outage" "-reconnect" "$wf"
assert_contains "and asks again when the server tells it to wait" "-retry-deferred" "$wf"
assert_contains "the drill reads the harness's own verdict" \
  "loadtest-quic-incluster.sh collect" "$wf"
assert_contains "the drill removes the machines it enrolled" \
  "/api/v1/devices/" "$wf"

# The register entry this closes: the herd was given a stay shorter than the
# scenarios that need it, so its time ran out inside the last one.
hold="$(printf '%s\n' "$wf" | grep -oE -- '-hold=[0-9]+m' | head -1 | tr -cd '0-9')"
if [ -n "$hold" ] && [ "$hold" -ge 30 ]; then
  pass "the herd's stay covers every scenario that needs it"
else
  fail "the herd's stay is ${hold:-unset} minutes, which the four scenarios outlast"
fi

# The node-exporter selector is read against the labels the monitoring chart renders.
kernel_step="$(
  python3 - "$WORKFLOW" <<'PY'
import sys, yaml

with open(sys.argv[1], encoding="utf-8") as fh:
    doc = yaml.safe_load(fh)
for job in doc.get("jobs", {}).values():
    for step in job.get("steps", []):
        if step.get("name") == "Record what the node's kernel offers":
            print(step.get("run", ""))
PY
)"
exporter_selector="$(grep -oE 'get pods -l [^ ]+' <<<"$kernel_step" || true)"
exporter_selector="${exporter_selector##* }"
monitoring_release="$(grep -oE 'helm upgrade --install [a-z0-9-]+ deploy/helm/monitoring' \
  "$REPO_ROOT/.github/workflows/cd.yml" || true)"
monitoring_release="$(awk '{ print $4 }' <<<"$monitoring_release")"
if [ -z "$exporter_selector" ] || [ -z "$monitoring_release" ]; then
  fail "the kernel step's selector and the monitoring release name are both readable (selector=[$exporter_selector] release=[$monitoring_release])"
else
  render="$(helm template "$monitoring_release" "$REPO_ROOT/deploy/helm/monitoring" 2>/dev/null || true)"
  selected="$(
    python3 -c '
import sys, yaml

wanted = dict(pair.split("=", 1) for pair in sys.argv[1].split(","))
docs = list(yaml.safe_load_all(sys.stdin))
for doc in docs:
    if not doc or doc.get("kind") not in ("Deployment", "DaemonSet", "StatefulSet"):
        continue
    labels = doc["spec"]["template"]["metadata"].get("labels", {})
    if all(labels.get(k) == v for k, v in wanted.items()):
        print(doc["kind"] + "/" + doc["metadata"]["name"])
' "$exporter_selector" <<<"$render"
  )"
  assert_eq "the kernel step's selector finds the node exporter the chart renders, and nothing else" \
    "DaemonSet/${monitoring_release}-node-exporter" "$selected"
fi

# Every path through the step that ends green carries the kernel's release and its reading.
assert_lacks "the kernel step has no path that exits green without a reading" "exit 0" "$kernel_step"
assert_contains "the kernel's configuration is read from the node's boot directory" \
  '/host/root/boot/config-' "$kernel_step"

alert_env="$(
  python3 - "$WORKFLOW" <<'PY'
import sys, yaml

with open(sys.argv[1], encoding="utf-8") as fh:
    doc = yaml.safe_load(fh)
for step in doc["jobs"]["alert"]["steps"]:
    if step.get("name") == "Send Telegram alert":
        print(step.get("env", {}).get("NOT_STARTED", ""))
PY
)"
# shellcheck disable=SC2016 # the workflow's expression text, compared unexpanded
assert_eq "the alert reads the reason from the drill job" \
  '${{ needs.network-drill.outputs.not_started }}' "$alert_env"

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
