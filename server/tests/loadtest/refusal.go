package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// apiRefusal is a call answered with an unexpected status, carrying the server's account of why.
type apiRefusal struct {
	Method string
	Path   string
	Status int
	Want   int
	// Detail is the server's explanation trimmed to a line; it tells identical statuses apart.
	Detail string
}

func (r *apiRefusal) Error() string {
	if r.Detail == "" {
		return fmt.Sprintf("%s %s: server answered %d, expected %d", r.Method, r.Path, r.Status, r.Want)
	}
	return fmt.Sprintf("%s %s: server answered %d (%s), expected %d",
		r.Method, r.Path, r.Status, r.Detail, r.Want)
}

// detailMaxBytes caps how much of a refused reply is read; real bodies are one short JSON object.
const detailMaxBytes = 512

// detailOf is what the server said about a refusal, as one line.
func detailOf(body io.Reader) string {
	raw, err := io.ReadAll(io.LimitReader(body, detailMaxBytes))
	if err != nil {
		return ""
	}

	// A {"error": "..."} body yields the message alone; any other shape travels whole.
	var said struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &said); err == nil && said.Error != "" {
		return said.Error
	}
	return strings.Join(strings.Fields(string(raw)), " ")
}
