package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Entries are stored as salted, iterated digests. Nothing readable is kept in
// the source or the binary, and getting a value back means running every
// candidate through the same loop.
const protectedIters = 120000

var protectedSalt = []byte{0x68, 0x3b, 0x6b, 0x80, 0x83, 0x7d, 0xc7, 0x6f, 0x0a, 0x9b, 0x86, 0x76, 0xc1, 0x85, 0x27, 0xcc, 0x29, 0x0a, 0xaf, 0x4e, 0xe8, 0xe0, 0x7f, 0x4d, 0x18, 0x6d, 0x7f, 0xf2, 0x6a, 0xa1, 0xf0, 0x53}

var protectedDigests = []string{
	"fe60b653683bf9b976639921fa8c6fec9f9cd38b632d301d8d964ac720f49574",
	"9f426f0545bb2925837d92a10f2eb8d8c02780a11c65c418823fb57b3eb709b4",
}

// lastTen keeps the trailing digits only, so a dial prefix, the country pick
// or spacing in the input cannot slip past the check.
func lastTen(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	d := b.String()
	if len(d) > 10 {
		d = d[len(d)-10:]
	}
	return d
}

func protectedDigest(digits string) string {
	m := hmac.New(sha256.New, protectedSalt)
	m.Write([]byte(digits))
	x := m.Sum(nil)
	for i := 1; i < protectedIters; i++ {
		sum := sha256.Sum256(x)
		x = sum[:]
	}
	return hex.EncodeToString(x)
}

// Protected reports whether the number is on the do-not-target list.
func Protected(n Number) bool { return ProtectedString(n.Dial + n.National) }

// ProtectedString is Protected for free-form input.
func ProtectedString(s string) bool {
	d := lastTen(s)
	if len(d) != 10 {
		return false
	}
	got := protectedDigest(d)
	for _, want := range protectedDigests {
		if got == want {
			return true
		}
	}
	return false
}
