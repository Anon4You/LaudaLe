// Package api holds the endpoint bank and request construction.
package api

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed data/endpoints.dat
var bankBlob []byte

// Endpoint is one request template.
type Endpoint struct {
	Name        string            `json:"name"`
	URL         string            `json:"url"`
	Method      string            `json:"method"`
	Headers     map[string]string `json:"headers"`
	Body        string            `json:"body"`
	Category    string            `json:"category"`
	DelayMS     int64             `json:"delay_ms"`
	PhoneFormat string            `json:"phone_format"`
	Relay       bool              `json:"relay"`
}

type bank struct {
	Version  int        `json:"version"`
	Services []Endpoint `json:"services"`
}

// Load returns every embedded endpoint.
func Load() ([]Endpoint, error) {
	raw, err := OpenBank(bankBlob)
	if err != nil {
		return nil, fmt.Errorf("open endpoint bank: %w", err)
	}
	var b bank
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("parse endpoint bank: %w", err)
	}
	if len(b.Services) == 0 {
		return nil, fmt.Errorf("endpoint bank is empty")
	}
	return b.Services, nil
}

// Select filters by category. "mix" and "all" keep everything; relay
// endpoints (third-party bomber instances) are optional and off by default.
func Select(eps []Endpoint, category string, includeRelay bool) []Endpoint {
	category = strings.ToLower(strings.TrimSpace(category))
	out := make([]Endpoint, 0, len(eps))
	for _, e := range eps {
		if e.Relay && !includeRelay {
			continue
		}
		if category == "mix" || category == "all" || category == "" {
			out = append(out, e)
			continue
		}
		if e.Category == category {
			out = append(out, e)
		}
	}
	return out
}

// Categories lists the categories present in the bank, in stable order.
func Categories(eps []Endpoint) []string {
	seen := map[string]bool{"mix": true}
	var out []string
	for _, e := range eps {
		if !seen[e.Category] {
			seen[e.Category] = true
			out = append(out, e.Category)
		}
	}
	return out
}

// CategoryCounts returns name -> endpoint count.
func CategoryCounts(eps []Endpoint) map[string]int {
	m := map[string]int{"mix": len(eps)}
	for _, e := range eps {
		m[e.Category]++
	}
	return m
}
