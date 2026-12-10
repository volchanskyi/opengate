#!/usr/bin/env python3
"""Names the harness unit tests that call no harness function with six or more paths through it,
and every unit test in the load-test kit, which holds none.

Usage:
  harness-test-check.py sweep <dir>...                  judge every test in each Go harness folder
  harness-test-check.py file <dir> <test file> <content> judge the tests a write adds or changes

A test is judged by the harness functions it calls itself, reading through helpers in test files.
A test that reads files outside its own folder checks the repository and is left alone.
PMAT's cyclomatic complexity scores each function; five paths or fewer is glue, which CRAP's line
of 30 leaves untested.

Exit codes:
  0  every judged test calls a harness function of six or more paths
  1  at least one judged test calls only glue, or the load-test kit holds a test
  2  PMAT is missing or could not score a folder
"""

import os
import re
import sys

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "lib"))
from pmat_functions import functions

LIMIT = 6
# The load-test kit is proven by the nightly legs that run it, so it holds no unit test.
NO_TESTS = {"server/tests/loadtest", "server/tests/storeprobe", "server/tests/cpubench"}
TEST_RE = re.compile(r"Test(?:[A-Z_0-9]|$)")
TEST_BODY_RE = re.compile(r"^func (Test\w*)\(.*?^}", re.MULTILINE | re.DOTALL)
# A call's name, and the identifier before its dot when it has one.
CALL_RE = re.compile(r"(?:\b([A-Za-z_]\w*)\s*\.\s*)?\b([A-Za-z_]\w*)\s*\(")
# A test that reads files beyond its folder, or the server binary's packages, checks the repository.
REPOSITORY_RE = re.compile(
    r'"\.\.",\s*"\.\."|\.\./\.\./|profileDir\(\)|repoRoot\(|"go",\s*"list"|runtime\.Caller')


def is_test(fn):
    return fn["test_file"] and TEST_RE.match(fn["name"]) and fn["name"] != "TestMain"


def calls(fn):
    """Names the calls in a function's body, leaving out those into imported packages."""
    return [name for qualifier, name in CALL_RE.findall(fn["body"])
            if qualifier not in fn["outside"]]


def reached(test, helpers):
    """Yields the test and every helper in a test file it reaches through calls."""
    seen, pending = {test["name"]}, [test]
    while pending:
        fn = pending.pop()
        yield fn
        for name in calls(fn):
            if name in helpers and name not in seen:
                seen.add(name)
                pending.extend(helpers[name])


def best_call(bodies, scores):
    """Returns the harness function with the most paths among the calls in bodies."""
    named = [(scores[name], name) for fn in bodies for name in calls(fn) if name in scores]
    return max(named, default=(0, ""))


def judge(found, wanted):
    """Returns a line for each wanted test that calls only glue."""
    scores, helpers = {}, {}
    for fn in found:
        if not fn["test_file"]:
            scores[fn["name"]] = max(scores.get(fn["name"], 0), fn["paths"])
        elif not TEST_RE.match(fn["name"]):
            helpers.setdefault(fn["name"], []).append(fn)
    refused = []
    for fn in filter(lambda fn: is_test(fn) and wanted(fn), found):
        bodies = list(reached(fn, helpers))
        if any(REPOSITORY_RE.search(body["body"]) for body in bodies):
            continue
        paths, name = best_call(bodies, scores)
        if paths < LIMIT:
            called = f"{name}, {paths} paths" if name else "no harness function"
            refused.append(f"{fn['file']}:{fn['line']} {fn['name']} calls only glue: {called}")
    return refused


def go_files(folder):
    return sorted(f for f in os.listdir(folder) if f.endswith(".go"))


def sweep(folders):
    """Judges every test in each folder."""
    refused = []
    for folder in folders:
        if os.path.normpath(folder) in NO_TESTS:
            refused += [f"{os.path.join(folder, f)}: the load-test kit holds no unit test"
                        for f in go_files(folder) if f.endswith("_test.go")]
            continue
        shown = {os.path.normpath(os.path.join(folder, f)): os.path.join(folder, f)
                 for f in go_files(folder)}
        refused += judge(functions(folder, go_files(folder), shown), lambda fn: True)
    return refused


def test_bodies(path):
    """Maps each test in a file to its body; a file not yet written has none."""
    if not os.path.exists(path):
        return {}
    with open(path, encoding="utf-8") as fh:
        return {m.group(1): m.group(0) for m in TEST_BODY_RE.finditer(fh.read())}


def one_file(folder, target, content):
    """Judges the tests a write leaves in target that are new or differ from the file on disk."""
    before, after = test_bodies(target), test_bodies(content)
    changed = {name for name, body in after.items() if before.get(name) != body}
    name = os.path.basename(target)
    paths = [f for f in go_files(folder) if f != name] + [os.path.abspath(content)]
    found = functions(folder, paths, {os.path.abspath(content): target})
    return judge(found, lambda fn: fn["file"] == target and fn["name"] in changed)


def main():
    """Runs the mode the arguments name and exits 1 when a test calls only glue."""
    if len(sys.argv) >= 3 and sys.argv[1] == "sweep":
        refused = sweep(sys.argv[2:])
    elif len(sys.argv) == 5 and sys.argv[1] == "file":
        refused = one_file(sys.argv[2], sys.argv[3], sys.argv[4])
    else:
        print(__doc__, file=sys.stderr)
        sys.exit(2)
    for line in refused:
        print(line)
    sys.exit(1 if refused else 0)


main()
