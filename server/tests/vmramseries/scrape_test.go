package vmramseries

import (
	"regexp"
	"strconv"
	"strings"
)

// promSample is one exposition line: the raw label block between the braces, and the value.
type promSample struct {
	labels string
	value  float64
}

// promSamples returns every sample of one metric family, skipping comments and unparsable lines.
func promSamples(body, name string) []promSample {
	var out []promSample
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cut := strings.IndexAny(line, "{ ")
		if cut < 0 || line[:cut] != name {
			continue
		}

		labels, rest := "", line[cut:]
		if line[cut] == '{' {
			end := strings.LastIndex(line, "}")
			if end < 0 {
				continue
			}
			labels, rest = line[cut+1:end], line[end+1:]
		}
		// A trailing timestamp is optional; the value is the first field after the label block.
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		value, err := strconv.ParseFloat(fields[0], 64)
		if err != nil {
			continue
		}
		out = append(out, promSample{labels: labels, value: value})
	}
	return out
}

// promGauge returns the value of a single-sample family, and whether the scrape carried it.
func promGauge(body, name string) (float64, bool) {
	samples := promSamples(body, name)
	if len(samples) != 1 {
		return 0, false
	}
	return samples[0].value, true
}

// promSum totals every sample of a family, such as on-disk bytes split across storage parts.
func promSum(body, name string) float64 {
	var total float64
	for _, sample := range promSamples(body, name) {
		total += sample.value
	}
	return total
}

var labelPattern = regexp.MustCompile(`([a-zA-Z_][a-zA-Z0-9_]*)="([^"]*)"`)

// promLabel returns a label's value from the first sample of a family.
func promLabel(body, name, label string) string {
	samples := promSamples(body, name)
	if len(samples) == 0 {
		return ""
	}
	for _, match := range labelPattern.FindAllStringSubmatch(samples[0].labels, -1) {
		if match[1] == label {
			return match[2]
		}
	}
	return ""
}
