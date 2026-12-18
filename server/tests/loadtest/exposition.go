package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// serverMetricsTimeout bounds the read. The page is small and local; a read that
// hangs would hold the end of a run for no useful reason.
const serverMetricsTimeout = 15 * time.Second

// readExposition reads one reading off the server's metrics page, warning with what it names;
// no address, or no reading, gives nil.
func readExposition[T any](metricsURL, what string, parse func(string) (T, error)) *T {
	if metricsURL == "" {
		return nil
	}
	page, err := fetchExpositionPage(metricsURL)
	if err != nil {
		fmt.Printf("::warning::could not read %s: %v\n", what, err)
		return nil
	}
	reading, err := parse(page)
	if err != nil {
		fmt.Printf("::warning::%v\n", err)
		return nil
	}
	return &reading
}

// countedBetween is what the server counted between two readings; either missing gives nil.
func countedBetween[T interface{ Since(T) T }](before, after *T) *T {
	if before == nil || after == nil {
		return nil
	}
	run := (*after).Since(*before)
	return &run
}

// fetchExpositionPage reads the target's exposition once, from the server's cluster-only
// listener that baseURL names.
func fetchExpositionPage(baseURL string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), serverMetricsTimeout)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(baseURL, "/")+"/metrics", nil)
	if err != nil {
		return "", fmt.Errorf("build metrics request: %w", err)
	}

	response, err := (&http.Client{Timeout: serverMetricsTimeout}).Do(request)
	if err != nil {
		return "", fmt.Errorf("read server metrics: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("read server metrics: server answered %d", response.StatusCode)
	}

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return "", fmt.Errorf("read server metrics: %w", err)
	}
	return string(body), nil
}
