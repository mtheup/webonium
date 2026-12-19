// Package runtime serves installed apps on their own origins and launches them.
package runtime

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

// Auth issues and verifies API tokens. A token names its owner (subject):
// "shell", "cli" or "app:<id>". Tokens live as long as the daemon runs.
type Auth struct{ secret []byte }

func NewAuth() *Auth {
	s := make([]byte, 32)
	if _, err := rand.Read(s); err != nil {
		panic(err)
	}
	return &Auth{secret: s}
}

func (a *Auth) mac(subject string) string {
	m := hmac.New(sha256.New, a.secret)
	m.Write([]byte(subject))
	return hex.EncodeToString(m.Sum(nil))
}

func (a *Auth) Issue(subject string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(subject)) + "." + a.mac(subject)
}

func (a *Auth) Verify(token string) (string, bool) {
	p, sig, ok := strings.Cut(token, ".")
	if !ok {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(p)
	if err != nil {
		return "", false
	}
	subject := string(raw)
	if !hmac.Equal([]byte(sig), []byte(a.mac(subject))) {
		return "", false
	}
	return subject, true
}
