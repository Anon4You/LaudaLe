package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func num(dial, national string) Number { return Number{Dial: dial, National: national} }

func TestFormatPhone(t *testing.T) {
	ind := num("91", "9876543210")
	uk := num("44", "7911123456")
	cases := []struct {
		in     Number
		format string
		want   string
	}{
		{ind, "raw", "9876543210"},
		{ind, "with_plus91", "+919876543210"},
		{ind, "91-", "91-9876543210"},
		{ind, "91", "919876543210"},
		{uk, "raw", "7911123456"},
		{uk, "with_plus91", "+447911123456"},
		{uk, "91", "447911123456"},
	}
	for _, c := range cases {
		if got := FormatPhone(c.in, c.format); got != c.want {
			t.Errorf("FormatPhone(%v,%q) = %q, want %q", c.in, c.format, got, c.want)
		}
	}
}

func TestRequestSubstitution(t *testing.T) {
	e := Endpoint{
		Name:     "test",
		URL:      "https://example.com/otp?p={phone}&p91={phone91}&pp={phone+91}&u={uuid}&t={timestamp}&pan={random_pan}",
		Method:   "POST",
		Body:     `{"mobile":"{phone}"}`,
		Headers:  map[string]string{"Content-Type": "application/json"},
		Category: "sms",
	}
	req, err := e.Request(context.Background(), num("91", "9876543210"))
	if err != nil {
		t.Fatal(err)
	}
	u := req.URL.String()
	if strings.ContainsAny(u, "{}") {
		t.Fatalf("unsubstituted placeholder left in url: %s", u)
	}
	if !strings.Contains(u, "p=9876543210") || !strings.Contains(u, "p91=919876543210") {
		t.Fatalf("phone not substituted: %s", u)
	}
	if !strings.Contains(u, "pp=%2B919876543210") && !strings.Contains(u, "pp=+919876543210") {
		t.Fatalf("+91 form missing: %s", u)
	}
	if req.Header.Get("User-Agent") == "" {
		t.Fatal("no user agent set")
	}
	if req.Header.Get("X-Forwarded-For") == "" {
		t.Fatal("no spoofed client ip set")
	}
	if req.Header.Get("Content-Type") != "application/json" {
		t.Fatal("content type lost")
	}
}

func TestParseTargets(t *testing.T) {
	india := LookupCountry("IN")
	got := ParseTargets("9876543210, 9876543211 +919876543212 9876543210", india)
	want := []string{"9876543210", "9876543211", "9876543212"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i].National != want[i] || got[i].Dial != "91" {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestParseTargetsOtherCountries(t *testing.T) {
	cases := []struct {
		country Country
		in      string
		want    Number
	}{
		{LookupCountry("GB"), "07911 123456", num("44", "7911123456")},
		{LookupCountry("GB"), "+44 7911 123456", num("44", "7911123456")},
		{LookupCountry("US"), "415-555-2671", num("1", "4155552671")},
		{LookupCountry("US"), "+1 (415) 555-2671", num("1", "4155552671")},
		{LookupCountry("IN"), "9123456789", num("91", "9123456789")}, // starts with 91, still 10 digits
		{LookupCountry("IN"), "919876543210", num("91", "9876543210")},
	}
	for _, c := range cases {
		got, ok := ParseNumber(c.in, c.country)
		if !ok || got != c.want {
			t.Errorf("ParseNumber(%q, %s) = %v,%v want %v", c.in, c.country.ISO2, got, ok, c.want)
		}
	}
	if _, ok := ParseNumber("123", LookupCountry("IN")); ok {
		t.Error("accepted a three-digit number")
	}
}

func TestParseTargetsGrouping(t *testing.T) {
	gb := LookupCountry("GB")
	got := ParseTargets("07911 123456", gb)
	if len(got) != 1 || got[0].National != "7911123456" {
		t.Fatalf("grouped number parsed as %v", got)
	}
	// Two spaced numbers stay two numbers.
	ind := LookupCountry("IN")
	two := ParseTargets("98765 43210 98765 43211", ind)
	if len(two) != 2 || two[0].National != "9876543210" || two[1].National != "9876543211" {
		t.Fatalf("spaced pair parsed as %v", two)
	}
	// Comma and newline separate; both groups survive.
	mixed := ParseTargets("07911 123456, 07911 654321", gb)
	if len(mixed) != 2 {
		t.Fatalf("comma pair parsed as %v", mixed)
	}
}

func TestDetectCountry(t *testing.T) {
	serve := func(body string, code int) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
			fmt.Fprint(w, body)
		}))
	}
	cases := []struct {
		body string
		code int
		want string
	}{
		{"IN\n", 200, "IN"},
		{"gb", 200, "GB"},
		{`{"country":"JP"}`, 200, "JP"},
		{"", 500, ""},
		{"ZZ", 200, ""},
		{"nonsense", 200, ""},
	}
	old := ipinfoURL
	defer func() { ipinfoURL = old }()
	for _, c := range cases {
		srv := serve(c.body, c.code)
		ipinfoURL = srv.URL
		got, err := DetectCountry(context.Background())
		srv.Close()
		if c.want == "" {
			if err == nil {
				t.Errorf("body %q: expected an error, got %s", c.body, got.ISO2)
			}
			continue
		}
		if err != nil || got.ISO2 != c.want {
			t.Errorf("body %q: got %s, %v", c.body, got.ISO2, err)
		}
	}
}

func TestLookupCountry(t *testing.T) {
	for _, q := range []string{"in", "IN", "91", "+91", "india", "India"} {
		if got := LookupCountry(q); got.ISO2 != "IN" {
			t.Errorf("LookupCountry(%q) = %s", q, got.ISO2)
		}
	}
	if got := LookupCountry("nowhere"); got.ISO2 != DefaultCountry.ISO2 {
		t.Errorf("fallback = %s", got.ISO2)
	}
}

func TestBankLoads(t *testing.T) {
	eps, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(eps) < 100 {
		t.Fatalf("bank too small: %d", len(eps))
	}
	for _, e := range eps {
		if e.Name == "" || e.URL == "" || e.Category == "" {
			t.Fatalf("malformed endpoint: %+v", e)
		}
		if !strings.HasPrefix(e.URL, "http") {
			t.Fatalf("bad url: %s", e.URL)
		}
	}
	if len(Select(eps, "call", false)) == 0 || len(Select(eps, "mix", false)) == 0 {
		t.Fatal("category selection returned nothing")
	}
	if len(Select(eps, "sms", true)) <= len(Select(eps, "sms", false)) {
		t.Fatal("relay toggle has no effect")
	}
}
