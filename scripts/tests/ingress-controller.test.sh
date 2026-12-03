#!/usr/bin/env bash
# Holds the ingress controller's values file and the opengate chart to running with no snippets.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
VALUES="$REPO_ROOT/deploy/ingress-nginx/values.yaml"
CHART="$REPO_ROOT/deploy/helm/opengate"

PASS=0
FAIL=0
pass() {
  PASS=$((PASS + 1))
  printf '  ok   %s\n' "$1"
}
fail() {
  FAIL=$((FAIL + 1))
  printf '  FAIL %s\n' "$1" >&2
}
contains() {
  if grep -qF -- "$2" <<<"$3"; then pass "$1"; else fail "$1 (missing [$2] in [$3])"; fi
}
lacks() {
  if grep -qF -- "$2" <<<"$3"; then fail "$1 (found [$2] in [$3])"; else pass "$1"; fi
}

REAL_HELM="$(command -v helm || true)"

echo "ingress-controller:"
echo "▶ the values file"
values_report="$(
  python3 - "$VALUES" <<'PY'
import sys

import yaml

with open(sys.argv[1], encoding="utf-8") as handle:
    controller = yaml.safe_load(handle)["controller"]
config = controller.get("config") or {}
annotations = (controller.get("service") or {}).get("annotations") or {}
print(f"chart-snippets={controller.get('allowSnippetAnnotations')}")
print(f"config-snippets={config.get('allow-snippet-annotations')}")
print(f"risk-level={'annotations-risk-level' in config}")
print(f"subnet={any('subnet' in key for key in annotations)}")
PY
)"
contains "the chart is told snippets are off" "chart-snippets=False" "$values_report"
contains "the controller's own setting says snippets are off" "config-snippets=false" "$values_report"
contains "no risk level is overridden" "risk-level=False" "$values_report"
contains "the values name no subnet" "subnet=False" "$values_report"

echo "▶ the opengate chart"
if [ -z "$REAL_HELM" ]; then
  fail "helm is not installed, so the chart cannot be rendered"
else
  for overlay in values-production.yaml values-staging.yaml; do
    render="$("$REAL_HELM" template opengate "$CHART" -f "$CHART/$overlay" 2>&1)"
    contains "the chart renders with $overlay" "kind: Ingress" "$render"
    lacks "the chart renders no headers ConfigMap with $overlay" "custom-headers" "$render"
    lacks "the Ingress carries no snippet with $overlay" "snippet" "$render"
  done
fi

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
