"""Lists the functions of Go files with the paths through each, as PMAT counts them."""

import json
import os
import re
import subprocess
import sys

METHOD_RE = re.compile(r"\s*func\s*\([^)]*\)\s*([A-Za-z_]\w*)")
PLAIN_RE = re.compile(r"\s*func\s+([A-Za-z_]\w*)")
IMPORT_BLOCK_RE = re.compile(r"^import\s*(\(.*?^\)|\"[^\"]+\")", re.MULTILINE | re.DOTALL)
IMPORT_RE = re.compile(r'^\s*(?:import\s+)?(?:([A-Za-z_]\w*|\.)\s+)?"([^"]+)"', re.MULTILINE)
VERSION_RE = re.compile(r"v\d+")
# The test's own handle, whose methods are the testing package's.
TESTING_HANDLES = {"t", "b", "tb", "f"}


def score_files(folder, paths):
    """Returns PMAT's per-file function list for paths, run from inside folder."""
    command = ["pmat", "analyze", "complexity", "--files", ",".join(paths), "--top-files", "0",
               "--format", "json"]
    try:
        out = subprocess.run(command, cwd=folder, capture_output=True, text=True,
                             check=True).stdout
        return json.loads(out)["summary"]["files"]
    except (OSError, subprocess.CalledProcessError, ValueError, KeyError) as err:
        print(f"PMAT could not score {folder}: {err}", file=sys.stderr)
        sys.exit(2)


def package_name(alias, path):
    """Returns the name a file uses for one import: its alias, or the path's last element."""
    if alias:
        return alias
    parts = path.split("/")
    last = parts[-2] if VERSION_RE.fullmatch(parts[-1]) and len(parts) > 1 else parts[-1]
    return re.sub(r"\.v\d+$", "", last).split("-")[-1]


def imported_names(text):
    """Returns the names a Go file refers to its imported packages by."""
    block = IMPORT_BLOCK_RE.search(text)
    found = IMPORT_RE.findall(block.group(1)) if block else []
    return {package_name(alias, path) for alias, path in found}


def function_name(header):
    """Reads a function's name from its signature, since PMAT names every Go method func."""
    match = METHOD_RE.match(header) or PLAIN_RE.match(header)
    return match.group(1) if match else None


def functions(folder, paths, shown):
    """Lists each function with its name, file, body, imports and paths through it."""
    found = []
    for entry in score_files(folder, paths):
        path = os.path.normpath(os.path.join(folder, entry["path"]))
        with open(path, encoding="utf-8") as fh:
            text = fh.read()
        lines = text.split("\n")
        outside = imported_names(text) | TESTING_HANDLES
        name_of = shown.get(path, path)
        for fn in entry["functions"]:
            name = function_name(lines[fn["line_start"] - 1])
            if name:
                found.append({
                    "name": name, "file": name_of, "line": fn["line_start"],
                    "test_file": name_of.endswith("_test.go"),
                    "paths": fn["metrics"]["cyclomatic"], "outside": outside,
                    "body": "\n".join(lines[fn["line_start"] - 1:fn["line_end"]]),
                })
    return found
