package api

import (
	"strings"
)

// Number is one target: a national number and the country it belongs to.
type Number struct {
	Dial     string // "91"
	National string // digits only, no trunk zero, no dial code
}

// E164 is the display form: +919876543210.
func (n Number) E164() string { return "+" + n.Dial + n.National }

// ID keys a running target, so the same number and mode never runs twice.
func (n Number) ID() string { return n.Dial + "|" + n.National }

// ParseTargets turns free-form input into unique numbers for one country.
// Entries are separated by commas, semicolons and newlines; spaces and dashes
// inside an entry are grouping ("07911 123456" is one number, not two).
func ParseTargets(raw string, c Country) []Number {
	entries := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\t'
	})
	seen := map[string]bool{}
	var out []Number
	for _, entry := range entries {
		for _, chunk := range groupDigits(entry) {
			n, ok := ParseNumber(chunk, c)
			if !ok || seen[n.ID()] {
				continue
			}
			seen[n.ID()] = true
			out = append(out, n)
		}
	}
	return out
}

// groupDigits re-assembles numbers that were typed with spaces or dashes.
// A run of short groups is one number; a run long enough to stand alone closes
// the group, so "98765 43210 98765 43211" is still two numbers.
func groupDigits(entry string) []string {
	var out []string
	var group string
	for _, tok := range strings.FieldsFunc(entry, func(r rune) bool {
		return r == ' ' || r == '-' || r == '(' || r == ')'
	}) {
		d := onlyDigits(tok)
		if d == "" {
			continue
		}
		if len(d) >= 7 {
			if group != "" {
				out = append(out, group)
				group = ""
			}
			out = append(out, d)
			continue
		}
		group += d
		if len(group) >= 10 {
			out = append(out, group)
			group = ""
		}
	}
	if group != "" {
		out = append(out, group)
	}
	return out
}

func onlyDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// ParseNumber normalises one entry. The country code is stripped when the user
// pasted it; a leading trunk zero is dropped, as E.164 requires.
func ParseNumber(raw string, c Country) (Number, bool) {
	digits := onlyDigits(raw)
	if digits == "" {
		return Number{}, false
	}

	// Strip the dial code only when the remainder is long enough to be a
	// national number on its own: "9123456789" is a number, "919876543210"
	// is a number with the code in front.
	d := c.Dial
	if strings.HasPrefix(digits, d) && len(digits)-len(d) > 9 {
		digits = digits[len(d):]
	}
	// Trunk prefix: 07911… → 7911…
	if len(digits) > 6 && strings.HasPrefix(digits, "0") {
		digits = strings.TrimLeft(digits, "0")
	}

	if len(digits) < 6 || len(digits) > 14 {
		return Number{}, false
	}
	if len(c.Dial)+len(digits) > 15 {
		return Number{}, false
	}
	return Number{Dial: c.Dial, National: digits}, true
}

// CountryOf returns the country matching a dial code, so a completed +CC
// number can be echoed back with its flag.
func CountryOf(dial string) Country { return LookupCountry(dial) }
