"""Names why a test file a Write, Edit or MultiEdit leaves tests a hook, skill or script.

Usage: script-test.py <tool> <target> <relative path> — reads HOOK_TOOL_INPUT_* variables.
Prints the reason; exit 0 with no output allows the write.
"""

import difflib
import os
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from resulting import current, resulting
from shell_tree import assignments, commands, params, parse, word_text

TREE = (
    r"(?:scripts/(?!tests/)|deploy/scripts/|deploy/router/|\.github/scripts/|\.github/actions/"
    r"|\.claude/hooks|\.claude/skills|load/k6/)"
)
ANCHORED_RE = re.compile(r"(?:\$[A-Za-z_][A-Za-z0-9_]*/|^\./)(?:\.\./)*" + TREE)
BARE_RE = re.compile(r"^(?:\./)?" + TREE)
UP_SCRIPT_RE = re.compile(r"/\.\./(?:[^\s/]+/)*[^\s/]+\.(?:sh|py|mjs|js)$")
# A temporary directory or a stand-in PATH marks the whole file as feeding made-up input.
MADE_UP_RE = re.compile(
    r"mktemp|TempDir\(|MkdirTemp\(|\bPATH=\S*\$\{?[A-Za-z_]\w*\}?[^:\s]*:\$\{?PATH\b"
)
WRAPPERS = {"exec", "env", "command", "bash", "sh", "source", ".", "python3", "python", "node",
            "timeout"}
READERS = {
    "grep", "egrep", "sed", "awk", "cat", "head", "tail", "diff", "cmp", "wc", "sort", "uniq",
    "yq", "jq", "test", "[", "[[", "printf", "echo", "basename", "dirname", "realpath",
    "readlink", "ls", "stat", "sha256sum", "git", "cp", "rm", "mkdir", "chmod", "shellcheck",
    "shfmt", "actionlint", "comm", "tr", "cut", "find", "trap", "touch", "mv", "ln", "cd",
}
SHELL_TEST_RE = re.compile(r"\.test\.sh$|\.bats$")
OTHER_TEST_RE = re.compile(r"_test\.(?:go|py)$|(?:^|/)test_[^/]+\.py$|\.(?:test|spec)\.(?:[cm]?js|ts)$")
SCOPE_RE = re.compile(r"^(?:scripts|deploy|\.github|\.claude|load)/")


def names_a_script(text):
    """Says whether a word's text names a hook, skill or script by a path that reaches it."""
    return bool(ANCHORED_RE.search(text) or UP_SCRIPT_RE.search(text))


def script_vars(tree):
    """Names the variables that hold a script: a value naming one, or expanding one that does."""
    pairs = list(assignments(tree))
    found = set()
    changed = True
    while changed:
        grown = {name for name, value in pairs if name not in found
                 and (names_a_script(word_text(value)) or params(value) & found)}
        found |= grown
        changed = bool(grown)
    return found


def literal(word):
    """Says whether a word is written out, with no expansion or substitution in it."""
    return bool(word) and not params(word) and "$()" not in word_text(word)


def is_script(word, found, first):
    """Says whether a word names a script; a bare tree path counts only as the command itself."""
    text = word_text(word)
    if names_a_script(text) or (first and BARE_RE.search(text)):
        return True
    return bool(params(word) & found)


def unwrapped(args):
    """Drops the wrappers before a command, such as env, timeout and bash, with their options."""
    args = list(args)
    while args and word_text(args[0]) in WRAPPERS:
        name = word_text(args.pop(0))
        if name == "timeout" and args:
            args.pop(0)
        while args and name != "bash" and word_text(args[0]).startswith("-"):
            args.pop(0)
    return args


def runs_script(args, found):
    """Says whether a command runs a script, as the command or as an argument to one no reader."""
    if is_script(args[0], found, True):
        return True
    return word_text(args[0]) not in READERS and any(is_script(a, found, False) for a in args[1:])


def script_runs(text):
    """Returns the lines that run a hook, skill or script on made-up input."""
    tree = parse(text)
    if tree is None:
        return set()
    made_up = bool(MADE_UP_RE.search(text))
    found = script_vars(tree)
    lines = set()
    for call, fed in commands(tree, text):
        fed = fed or any(literal(a.get("Value")) for a in call.get("Assigns") or [])
        args = unwrapped(call.get("Args") or []) if made_up or fed else []
        if args and runs_script(args, found):
            lines.add(call["Pos"]["Line"])
    return lines


def added_lines(before, after):
    """Returns the line numbers in after that before does not hold."""
    matcher = difflib.SequenceMatcher(a=before.splitlines(), b=after.splitlines(), autojunk=False)
    added = set()
    for tag, _, _, j1, j2 in matcher.get_opcodes():
        if tag in ("insert", "replace"):
            added.update(range(j1 + 1, j2 + 1))
    return added


def reason(tool, target, rel):
    """Returns why the write is refused, or None when it may go ahead."""
    if not SCOPE_RE.search(rel):
        return None
    if OTHER_TEST_RE.search(rel):
        return f"{rel} is a test beside the hooks, skills and scripts it would exercise."
    if not SHELL_TEST_RE.search(rel):
        return None
    before = current(target)
    after = resulting(tool, before)
    # An edit that fails to apply fails the tool call itself.
    if after is None:
        return None
    source = after.splitlines()
    runs = sorted(script_runs(after) & added_lines(before, after))
    if not runs:
        return None
    shown = "; ".join(f"{n}: {' '.join(source[n - 1].split())[:100]}" for n in runs[:3])
    return f"{rel} runs a hook, skill or script on made-up input, at line {shown}."


def main():
    """Prints the reason a write is refused; nothing printed lets it through."""
    found = reason(sys.argv[1], sys.argv[2], sys.argv[3])
    if found:
        print(found)


if __name__ == "__main__":
    main()
