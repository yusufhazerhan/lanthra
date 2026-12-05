// Package auth is Lanthra's server-mode security (F12.1, F12.4, F12.6; docs/12 §3–4): accounts,
// sessions, personal tokens, ingest keys and the guard in front of the API, MCP and panel.
// In local mode (the default) none of it applies: the server listens on 127.0.0.1 only.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Secret prefixes. They make leaked secrets easy to recognise and to scan for.
const (
	PrefixToken  = "lth_pat_" // personal access token (API, MCP, hooks)
	PrefixPublic = "lth_pub_" // public ingest key (browser)
	PrefixSecret = "lth_sec_" // secret ingest key (servers, OTLP, source maps)
)

// NewSecret returns a random secret with the prefix, its hash for storage, and a short display
// form ("lth_pat_Ab3d…") for lists.
func NewSecret(prefix string) (plain, hash, display string) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	plain = prefix + base64.RawURLEncoding.EncodeToString(b)
	return plain, Hash(plain), plain[:len(prefix)+4] + "…"
}

// Hash is how secrets are stored. They carry 256 random bits, so a fast hash is enough;
// passwords, which do not, use Argon2id below.
func Hash(secret string) string {
	h := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(h[:])
}

// Argon2id parameters: OWASP's minimum recommendation (19 MiB, 2 passes, 1 lane).
const (
	argonMemory  = 19 * 1024
	argonTime    = 2
	argonThreads = 1
	argonKeyLen  = 32
)

// MinPasswordLen is the shortest password accepted.
const MinPasswordLen = 12

var ErrWeakPassword = fmt.Errorf("parola en az %d karakter olmalı", MinPasswordLen)

// HashPassword returns a PHC-style Argon2id string.
func HashPassword(pw string) (string, error) {
	if len([]rune(pw)) < MinPasswordLen {
		return "", ErrWeakPassword
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pw), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// dummyHash is verified when an account does not exist, so a wrong e-mail takes as long as a
// wrong password and does not reveal which accounts exist.
var dummyHash, _ = HashPassword("lanthra-dummy-password")

// VerifyPassword checks pw against a HashPassword result in constant time.
func VerifyPassword(encoded, pw string) bool {
	if encoded == "" {
		encoded = dummyHash
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	if err := errors.Join(err1, err2); err != nil || len(want) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// SetupCode is the one-time code printed to the log on first start in server mode; whoever can
// read the server's log can create the first admin.
func SetupCode() string {
	b := make([]byte, 9)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	s := strings.ToUpper(base64.RawURLEncoding.EncodeToString(b))
	s = strings.NewReplacer("-", "X", "_", "Y").Replace(s)
	return s[:4] + "-" + s[4:8] + "-" + s[8:12]
}
