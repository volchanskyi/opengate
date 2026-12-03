"""Reads a Bash file's syntax tree, as the pinned shfmt prints it, for the hooks that judge tests."""

import json
import subprocess


def parse(text):
    """Returns the syntax tree of text, or None when shfmt cannot read it."""
    proc = subprocess.run(["shfmt", "-ln", "bash", "--to-json"], input=text,
                          capture_output=True, text=True, check=False)
    return json.loads(proc.stdout) if proc.returncode == 0 else None


def walk(node, stop=None):
    """Yields every mapping under node, leaving the inside of a node of type stop unread."""
    pending = [node]
    while pending:
        item = pending.pop()
        if isinstance(item, list):
            pending.extend(reversed(item))
        elif isinstance(item, dict):
            yield item
            if stop is None or item.get("Type") != stop:
                pending.extend(reversed(list(item.values())))


PART_TEXT = {
    "Lit": lambda part: part.get("Value", ""),
    "SglQuoted": lambda part: part.get("Value", ""),
    "DblQuoted": lambda part: word_text(part),
    "ParamExp": lambda part: "$" + part.get("Param", {}).get("Value", ""),
    "CmdSubst": lambda part: "$()",
}


def word_text(word):
    """Spells a word as written, with each expansion as $name and each substitution as $()."""
    parts = (word or {}).get("Parts") or []
    return "".join(PART_TEXT.get(part.get("Type"), lambda part: "")(part) for part in parts)


def params(word):
    """Names the variables a word expands, outside any command substitution in it."""
    return {node.get("Param", {}).get("Value", "") for node in walk(word, "CmdSubst")
            if node.get("Type") == "ParamExp"}


def assignments(tree):
    """Yields each variable a file assigns, by a bare assignment or a declaration, and its value."""
    for node in walk(tree):
        kind = node.get("Type")
        if kind == "CallExpr" and not node.get("Args"):
            pairs = node.get("Assigns") or []
        elif kind == "DeclClause":
            pairs = [arg for arg in node.get("Args") or [] if arg.get("Name")]
        else:
            continue
        for pair in pairs:
            yield pair["Name"]["Value"], pair.get("Value") or {}


def fed_by_redirect(node, text):
    """Says whether a here-document or a here-string feeds a statement."""
    return any(text[r["OpPos"]["Offset"]:].startswith("<<") for r in node.get("Redirs") or [])


def commands(node, text, fed=False):
    """Yields each command with whether a pipe, a here-document or a here-string feeds it."""
    if isinstance(node, list):
        for value in node:
            yield from commands(value, text, fed)
        return
    if not isinstance(node, dict):
        return
    if "Cmd" in node:
        fed = fed or fed_by_redirect(node, text)
    if node.get("Type") == "BinaryCmd":
        between = text[node["X"]["End"]["Offset"]:node["Y"]["Pos"]["Offset"]].strip()
        yield from commands(node["X"], text, fed)
        yield from commands(node["Y"], text, fed or between in ("|", "|&"))
        return
    if node.get("Type") == "CallExpr":
        yield node, fed
    for key, value in node.items():
        yield from commands(value, text, fed if key == "Cmd" else False)
