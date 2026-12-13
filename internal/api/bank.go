package api

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
)

// The endpoint bank is embedded sealed rather than as text: the shipped file is
// gzipped config behind an AEAD, so the URLs, headers and bodies are not
// readable in the repository, in a text scan of the binary, or by anything that
// greps for them. This is obfuscation, not secrecy — the key travels with the
// binary, as it must for the tool to work offline.

// keyParts are combined at run time so no single literal is the whole key.
var keyParts = [...][]byte{
	{0x47, 0x6c, 0x4c, 0x54, 0x5e, 0x54, 0xd6, 0x5e, 0x82, 0x8c, 0xd9, 0xd7, 0xce, 0xed, 0xb9, 0x23},
	{0xf7, 0xa1, 0x8b, 0x13, 0xb1, 0x6c, 0xaa, 0xb9, 0xcb, 0x42, 0x8c, 0x78, 0xfe, 0xac, 0x58, 0xe7},
	{0xd8, 0x3b, 0x57, 0x9f, 0xdc, 0x09, 0x0e, 0x0d, 0xe4, 0xec, 0x15, 0xcb, 0x54, 0xa8, 0x0b, 0x57},
	{0xcf, 0x27, 0xc6, 0x64, 0xad, 0x42, 0xdb, 0xf3, 0xc8, 0x3a, 0xd7, 0xdb, 0x70, 0x50, 0x47, 0x8d},
}

func bankKey() (key [32]byte) {
	h := sha256.New()
	for _, part := range keyParts {
		h.Write(part)
	}
	copy(key[:], h.Sum(nil))
	return key
}

func bankAEAD() (cipher.AEAD, error) {
	k := bankKey()
	block, err := aes.NewCipher(k[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// OpenBank unseals the embedded blob: decrypt, then gunzip.
func OpenBank(blob []byte) ([]byte, error) {
	aead, err := bankAEAD()
	if err != nil {
		return nil, err
	}
	const nonceSize = 12
	if len(blob) < nonceSize+aead.Overhead() {
		return nil, errors.New("bank blob is truncated")
	}
	plain, err := aead.Open(nil, blob[:nonceSize], blob[nonceSize:], nil)
	if err != nil {
		return nil, errors.New("bank blob failed authentication")
	}
	zr, err := gzip.NewReader(bytes.NewReader(plain))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr)
}

// SealBank is the inverse of OpenBank; the generator uses it.
func SealBank(plain []byte) ([]byte, error) {
	aead, err := bankAEAD()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(plain); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	nonce := make([]byte, 12)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, buf.Bytes(), nil), nil
}
