package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// FormatPhone renders the number in the shape the endpoint expects. The
// format names come from the bank ("with_plus91", "91-", "91") and describe
// the Indian shape; the country code is whatever the user selected.
func FormatPhone(n Number, format string) string {
	switch format {
	case "with_plus91":
		return "+" + n.Dial + n.National
	case "91-":
		return n.Dial + "-" + n.National
	case "91":
		return n.Dial + n.National
	default:
		return n.National
	}
}

// Request builds the live request for one target.
func (e Endpoint) Request(ctx context.Context, n Number) (*http.Request, error) {
	p := FormatPhone(n, e.PhoneFormat)
	// The bank's tokens are named after India ({phone91}, {phone+91}); the
	// values are built from the selected country.
	intl := n.Dial + n.National
	repl := strings.NewReplacer(
		"{phone}", p,
		"{number}", p,
		"{phone91}", intl,
		"{phone+91}", "+"+intl,
		"{uuid}", UUID(),
		"{timestamp}", fmt.Sprint(time.Now().UnixMilli()),
		"{random_id}", UUID(),
		"{random_md5}", Hex(16),
		"{random_pan}", RandomPAN(),
		"{duration}", "3",
	)

	url := repl.Replace(e.URL)
	body := repl.Replace(e.Body)

	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	verb := strings.ToUpper(e.Method)
	if verb == "" {
		verb = "GET"
	}
	req, err := http.NewRequestWithContext(ctx, verb, url, rd)
	if err != nil {
		return nil, err
	}

	for k, v := range e.Headers {
		req.Header.Set(k, repl.Replace(v))
	}
	req.Header.Set("User-Agent", RandomUA())
	ip := FakeIP()
	for _, h := range []string{"X-Forwarded-For", "X-Real-IP", "Client-IP"} {
		req.Header.Set(h, ip)
	}
	return req, nil
}

// IsSuccess reports whether the status means "the service accepted it".
func IsSuccess(code int) bool { return code >= 200 && code < 300 }

// IsDeadCode reports whether the status means the endpoint itself is gone or
// rejecting us permanently — the APK's dead-list trigger set.
func IsDeadCode(code int) bool {
	switch code {
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden,
		http.StatusNotFound, http.StatusMethodNotAllowed:
		return true
	}
	return false
}
