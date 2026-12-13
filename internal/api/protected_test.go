package api

import "testing"

func TestProtectedDigest(t *testing.T) {
	// Pins the salt, the round count and the input shape: if any of them
	// change, the stored digests stop matching and this fails first.
	if got := protectedDigest("0000000000"); got != "25c7c654ac665c41db759e425e1e3f8da0b59d1742768ac92377a31f1fba827e" {
		t.Fatalf("digest changed: %s", got)
	}
}

func TestLastTen(t *testing.T) {
	cases := map[string]string{
		"+44 7911 123456": "7911123456",
		"07911-123456":    "7911123456",
		"919876543210":    "9876543210",
		"98765 43210":     "9876543210",
		"123":             "123",
	}
	for in, want := range cases {
		if got := lastTen(in); got != want {
			t.Errorf("lastTen(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestProtectedIsSparse(t *testing.T) {
	if Protected(Number{Dial: "91", National: "9876543210"}) {
		t.Fatal("an ordinary test number is protected")
	}
	if ProtectedString("") || ProtectedString("123") {
		t.Fatal("short input is protected")
	}
}
