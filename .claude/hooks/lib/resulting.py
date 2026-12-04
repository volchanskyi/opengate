"""Prints the content a Write, Edit or MultiEdit leaves in a file, read from HOOK_TOOL_INPUT_*.

Usage: resulting.py <tool> <target>
An edit that fails to apply prints nothing and exits 1, since the tool call itself fails.
"""

import json
import os
import sys


def current(target):
    if not os.path.isfile(target):
        return ""
    with open(target, encoding="utf-8", errors="replace") as fh:
        return fh.read()


def apply(text, old, new, replace_all):
    if old == "" or old not in text:
        return None
    return text.replace(old, new) if replace_all else text.replace(old, new, 1)


def resulting(tool, before):
    env = os.environ
    if tool == "Write":
        return env.get("HOOK_TOOL_INPUT_CONTENT", "")
    if tool == "Edit":
        return apply(before, env.get("HOOK_TOOL_INPUT_OLD_STRING", ""),
                     env.get("HOOK_TOOL_INPUT_NEW_STRING", ""),
                     env.get("HOOK_TOOL_INPUT_REPLACE_ALL", "") in ("True", "true", "1"))
    try:
        edits = json.loads(env.get("HOOK_TOOL_INPUT_EDITS", "") or "[]")
    except ValueError:
        edits = []
    text = before
    for e in edits:
        if text is None:
            return None
        text = apply(text, e.get("old_string", ""), e.get("new_string", ""),
                     bool(e.get("replace_all")))
    return text


if __name__ == "__main__":
    after = resulting(sys.argv[1], current(sys.argv[2]))
    if after is None:
        sys.exit(1)
    sys.stdout.write(after)
