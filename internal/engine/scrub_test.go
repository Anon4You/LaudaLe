package engine

import "testing"

func TestScrubURLs(t *testing.T) {
	cases := []string{
		`Post "https://www.1mg.com/auth_api/v6/create_token": dial tcp: timeout`,
		`Get "http://relay.example.workers.dev/?p=91abcd": no such host`,
	}
	for _, in := range cases {
		out := scrubURLs(in)
		if endpointURL.MatchString(out) {
			t.Fatalf("url survived: %q", out)
		}
	}
	if got := scrubURLs("plain error"); got != "plain error" {
		t.Fatalf("plain error changed: %q", got)
	}
}
