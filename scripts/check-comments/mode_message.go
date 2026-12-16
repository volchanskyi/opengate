package main

import (
	"fmt"
	"io"
	"regexp"
	"strings"
)

// messageSharedCodes name the comment phrase rules a commit message is held to as well.
var messageSharedCodes = map[string]bool{"link": true, "date": true, "history": true, "person": true}

// messageOwnRules hold a message to the change it carries: no chooser, and no other commit.
var messageOwnRules = []phraseRule{
	{"attribution", regexp.MustCompile(`\bIvan\b|(?i:\b(my|your|his|her|their)\s+(call|choice|decision)s?\b|\b(decided|chose|approved)\b)`), nil},
	{"other-commit", regexp.MustCompile(`(?i)\b(next|later|earlier|previous|follow-on)\s+commits?\b|\b(was|were|used to|will|next step)\b|\bTODO\b`), nil},
}

// message reads a commit message on standard input and names each phrase the rules refuse.
func message(opts options, args []string) (int, error) {
	if len(args) != 0 {
		return 0, fmt.Errorf("message reads the message on standard input and takes no arguments")
	}
	body, err := io.ReadAll(opts.stdin)
	if err != nil {
		return 0, fmt.Errorf("read the message: %w", err)
	}
	found := checkMessage(string(body))
	for _, item := range found {
		fmt.Fprintln(opts.stdout, item.String())
	}
	if len(found) > 0 {
		return 1, nil
	}
	return 0, nil
}

// checkMessage matches across line breaks, and leaves the closing Plan: line to the commit guard.
func checkMessage(body string) []violation {
	lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	if last := len(lines) - 1; last >= 0 && strings.HasPrefix(strings.TrimSpace(lines[last]), "Plan:") {
		lines = lines[:last]
	}
	text := strings.Join(lines, "\n")
	rules := append([]phraseRule{}, messageOwnRules...)
	for _, rule := range phraseRules {
		if messageSharedCodes[rule.code] {
			rules = append(rules, rule)
		}
	}
	var found []violation
	for _, rule := range rules {
		for _, loc := range rule.pattern.FindAllStringIndex(text, -1) {
			match := strings.TrimLeft(text[loc[0]:loc[1]], " \t\n([")
			if rule.allow != nil && rule.allow(match, text[:loc[0]], text[loc[1]:], "") {
				continue
			}
			line := 1 + strings.Count(text[:loc[0]], "\n")
			found = append(found, violation{Path: "message", Line: line, Code: rule.code, Text: match})
		}
	}
	return found
}
