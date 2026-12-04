#!/usr/bin/env bash
# Lists the timed runs nobody has written up and what the newest CI, image build and CD runs found,
# and records a write-up giving each an outcome; until then the hooks hold every change and commit.
#
# Usage:
#   nightly-review.sh fetch             writes .claude/.markers/nightly.due from GitHub
#   nightly-review.sh done <write-up>   records a write-up kept outside the work tree
#
# Exit codes:
#   0  listed, or recorded
#   1  GitHub unreachable, or the write-up refused
#   2  usage
set -euo pipefail

ROOT="$(git rev-parse --show-toplevel 2>/dev/null)" || {
  echo "nightly-review: not inside a git work tree." >&2
  exit 2
}
MARKERS="$ROOT/.claude/.markers"
DUE="$MARKERS/nightly.due"
REVIEWED="$MARKERS/nightly.reviewed"
mkdir -p "$MARKERS"

unreachable() {
  echo "nightly-review: GitHub could not be reached; every file change stays held until a fetch succeeds." >&2
  exit 1
}

fetch() {
  local runs
  # A fetch cut short leaves this word, which holds every file as a failed fetch does.
  echo unreachable >"$DUE"
  runs="$(timeout 20 gh run list --event schedule --limit 200 \
    --json databaseId,workflowName,status,conclusion,createdAt,startedAt 2>/dev/null)" || unreachable
  touch "$REVIEWED"
  RUNS="$runs" python3 - "$ROOT/.github/workflows" "$REVIEWED" "$DUE" <<'PYEOF' || unreachable
import datetime as dt, glob, json, os, subprocess, sys
from concurrent.futures import ThreadPoolExecutor

import yaml

workflows_dir, reviewed_path, due_path = sys.argv[1:4]
runs = json.loads(os.environ["RUNS"] or "[]")
now = dt.datetime.now(dt.timezone.utc)
# A run starts up to about 10 h 35 min after its cron, so 12 hours on top of the period covers it.
LATE = dt.timedelta(hours=12)


def when(stamp):
    return dt.datetime.fromisoformat(stamp.replace("Z", "+00:00"))


def period(cron):
    _minute, hour, dom, month, dow = cron.split()[:5]
    if dow != "*":
        return dt.timedelta(days=7)
    if dom != "*" or month != "*":
        return dt.timedelta(days=31)
    if hour == "*" or "/" in hour or "," in hour:
        return dt.timedelta(hours=1)
    return dt.timedelta(days=1)


timed = []
for path in sorted(glob.glob(os.path.join(workflows_dir, "*.yml"))):
    with open(path, encoding="utf-8") as fh:
        doc = yaml.safe_load(fh) or {}
    # YAML reads the bare key `on` as true.
    triggers = doc.get("on", doc.get(True)) or {}
    schedule = triggers.get("schedule") if isinstance(triggers, dict) else None
    crons = [entry.get("cron") for entry in schedule or [] if entry.get("cron")]
    if crons:
        timed.append((os.path.basename(path), doc.get("name", ""), min(period(c) for c in crons)))

reviewed_runs, reviewed_missing = {}, set()
with open(reviewed_path, encoding="utf-8") as fh:
    for line in fh:
        parts = line.split()
        if len(parts) == 2 and parts[0].isdigit():
            reviewed_runs.setdefault(parts[1], set()).add(int(parts[0]))
        elif len(parts) == 3 and parts[1] == "missing":
            reviewed_missing.add((parts[0], parts[2]))

# The runs a push starts: CI on dev, then the image build and CD it triggers.
WATCHED = (("ci.yml", "&branch=dev&event=push"), ("build-image.yml", ""), ("cd.yml", ""))
FAILED_JOB = {"FAILURE", "TIMED_OUT", "STARTUP_FAILURE", "CANCELLED"}
FLAGGED_NOTE = {"WARNING", "FAILURE"}
FINDINGS_QUERY = """query($ids: [ID!]!) { nodes(ids: $ids) { ... on WorkflowRun { databaseId
  checkSuite { checkRuns(first: 100) { nodes { databaseId name conclusion
    steps(first: 100) { nodes { name conclusion } }
    annotations(first: 50) { nodes { annotationLevel message } } } } } } } }"""


def gh_json(*args):
    try:
        out = subprocess.run(["gh", *args], check=True, capture_output=True, text=True, timeout=20)
        return json.loads(out.stdout)
    except (OSError, subprocess.SubprocessError, ValueError):
        sys.exit(1)


def one_line(text):
    return " ".join((text or "").split())[:160]


def job_findings(job):
    """Yields (kind, text) for each thing a reviewer reads in one job of a run."""
    failed_steps = [s["name"] for s in job["steps"]["nodes"] if s["conclusion"] == "FAILURE"]
    if job["conclusion"] in FAILED_JOB:
        where = f" at {', '.join(failed_steps)}" if failed_steps else ""
        yield "failed-job", job["conclusion"].lower() + where
    elif job["conclusion"] == "SUCCESS":
        for step in failed_steps:
            yield "failed-step", step
    for note in job["annotations"]["nodes"]:
        if note["annotationLevel"] in FLAGGED_NOTE:
            yield note["annotationLevel"].lower(), note["message"]


def run_list(watched):
    workflow, query = watched
    return gh_json("api", "-X", "GET",
                   f"repos/{{owner}}/{{repo}}/actions/workflows/{workflow}/runs?per_page=10{query}")


# Each watched workflow's newest finished run is read once, until a write-up records it; the three
# lists are read at the same time.
pushed = []
with ThreadPoolExecutor(len(WATCHED)) as pool:
    listings = list(pool.map(run_list, WATCHED))
for (workflow, _), listed in zip(WATCHED, listings):
    finished = [r for r in listed.get("workflow_runs", []) if r.get("status") == "completed"]
    if finished:
        newest = max(finished, key=lambda r: r["id"])
        if newest["id"] not in reviewed_runs.get(workflow, set()):
            pushed.append((workflow, newest))

found = []
if pushed:
    ids = [arg for _, run in pushed for arg in ("-f", f"ids[]={run['node_id']}")]
    answer = gh_json("api", "-X", "POST", "graphql", "-f", f"query={FINDINGS_QUERY}", *ids)
    workflow_of = {run["id"]: workflow for workflow, run in pushed}
    for node in answer.get("data", {}).get("nodes") or []:
        if not node:
            continue
        run_id = node["databaseId"]
        for job in ((node.get("checkSuite") or {}).get("checkRuns") or {}).get("nodes", []):
            for n, (kind, text) in enumerate(job_findings(job), start=1):
                found.append(f'{run_id}.{job["databaseId"]}.{n} {workflow_of[run_id]} {kind} '
                             f'{one_line(job["name"])}: {one_line(text)}')

due = []
for workflow, name, every in timed:
    own = sorted((r for r in runs if r.get("workflowName") == name), key=lambda r: r["databaseId"])
    finished = [r for r in own if r.get("status") == "completed"]
    seen = reviewed_runs.get(workflow)
    # The first review of a workflow starts at its newest finished run.
    fresh = [r for r in finished if r["databaseId"] > max(seen)] if seen else finished[-1:]
    for r in fresh:
        due.append(f'{r["databaseId"]} {workflow} {r.get("conclusion") or "none"} {r["createdAt"]}')
    newest = own[-1] if own else None
    if newest is None or now - when(newest["createdAt"]) > every + LATE:
        last_id = str(newest["databaseId"]) if newest else "none"
        last_at = newest["createdAt"] if newest else "never"
        if (workflow, last_id) not in reviewed_missing:
            due.append(f"{workflow} missing {last_id} {last_at}")

due += found
with open(due_path, "w", encoding="utf-8") as fh:
    fh.write("".join(item + "\n" for item in due))
print(f"nightly-review: {len(timed)} timed workflows and {len(pushed)} new CI, image build and CD "
      f"run(s) read, {len(due)} item(s) due")
for item in due:
    print(f"  {item}")
PYEOF
}

record() {
  local writeup="$1" abs
  if [[ ! -f "$writeup" ]]; then
    echo "nightly-review: no write-up at '$writeup'." >&2
    exit 1
  fi
  abs="$(cd "$(dirname "$writeup")" && pwd)/$(basename "$writeup")"
  case "$abs" in
    "$ROOT"/*)
      echo "nightly-review: the write-up is inside the work tree, where it is content no proof saw; keep it under ~/.cache/opengate/nightly-review/." >&2
      exit 1
      ;;
    *) ;;
  esac
  if [[ ! -f "$DUE" ]] || grep -qx unreachable "$DUE"; then
    echo "nightly-review: there is no due list to answer; run scripts/nightly-review.sh fetch first." >&2
    exit 1
  fi
  python3 - "$DUE" "$writeup" "$REVIEWED" <<'PYEOF'
import re, sys

due_path, writeup_path, reviewed_path = sys.argv[1:4]
with open(due_path, encoding="utf-8") as fh:
    due = [line.split() for line in fh if line.strip()]
with open(writeup_path, encoding="utf-8") as fh:
    lines = fh.read().splitlines()
OUTCOME = r" (regression|broken-test|did-its-job|not-found): \S"
unanswered = [" ".join(item) for item in due
              if not any(re.match(re.escape(item[0]) + OUTCOME, line) for line in lines)]
if unanswered:
    print("nightly-review: the write-up gives these items no line of the form "
          "'<run id | workflow file> <regression | broken-test | did-its-job | not-found>: "
          "<evidence>':", file=sys.stderr)
    for item in unanswered:
        print(f"  {item}", file=sys.stderr)
    sys.exit(1)
def record_of(item):
    if item[1] == "missing":
        return f"{item[0]} missing {item[2]}"
    # A finding's first word is <run id>.<job id>.<n>, and its run is what is recorded.
    return f"{item[0].split('.')[0]} {item[1]}"


records = dict.fromkeys(record_of(item) for item in due)
with open(reviewed_path, "a", encoding="utf-8") as fh:
    fh.write("".join(record + "\n" for record in records))
open(due_path, "w", encoding="utf-8").close()
print(f"nightly-review: {len(due)} item(s) recorded; nothing is due")
PYEOF
}

case "${1:-}" in
  fetch) fetch ;;
  "done")
    if [[ "$#" -ne 2 ]]; then
      echo "usage: scripts/nightly-review.sh done <write-up>" >&2
      exit 2
    fi
    record "$2"
    ;;
  *)
    echo "usage: scripts/nightly-review.sh fetch | done <write-up>" >&2
    exit 2
    ;;
esac
