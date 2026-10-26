// Package auth: Passwort, Hashing, Sessions, CSRF und Brute-Force-Schutz.
package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"regexp"
	"time"
)

// Alphabet ist alphanumerisch ohne leicht verwechselbare Zeichen (0/O, 1/l/I).
const Alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

// FormatRe beschreibt das Passwortformat XXXXX-XXXX-XXXXX.
var FormatRe = regexp.MustCompile(`^[A-Za-z0-9]{5}-[A-Za-z0-9]{4}-[A-Za-z0-9]{5}$`)

// Generate erzeugt ein Passwort im Format XXXXX-XXXX-XXXXX mit crypto/rand.
func Generate() (string, error) {
	groups := []int{5, 4, 5}
	out := make([]byte, 0, 16)
	max := big.NewInt(int64(len(Alphabet)))
	for gi, n := range groups {
		if gi > 0 {
			out = append(out, '-')
		}
		for i := 0; i < n; i++ {
			k, err := rand.Int(rand.Reader, max) // gleichverteilt (Rejection-Sampling intern)
			if err != nil {
				return "", err
			}
			out = append(out, Alphabet[k.Int64()])
		}
	}
	return string(out), nil
}

// Record ist der gespeicherte Passwort-Hash (auth.json).
type Record struct {
	Alg  string `json:"alg"`
	Iter int    `json:"iter"`
	Salt string `json:"salt"`
	Hash string `json:"hash"`
}

const (
	MinIter = 100_000
	MaxIter = 1_000_000
	keyLen  = 32
)

// NewRecord hasht das Passwort mit PBKDF2-HMAC-SHA256 und zufälligem Salt.
func NewRecord(pw string, iter int) (Record, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return Record{}, err
	}
	dk, err := pbkdf2.Key(sha256.New, pw, salt, iter, keyLen)
	if err != nil {
		return Record{}, err
	}
	return Record{
		Alg:  "pbkdf2-sha256",
		Iter: iter,
		Salt: base64.StdEncoding.EncodeToString(salt),
		Hash: base64.StdEncoding.EncodeToString(dk),
	}, nil
}

// Verify vergleicht in konstanter Zeit.
func (r Record) Verify(pw string) bool {
	if r.Alg != "pbkdf2-sha256" || r.Iter < MinIter || r.Iter > MaxIter {
		return false
	}
	salt, err1 := base64.StdEncoding.DecodeString(r.Salt)
	want, err2 := base64.StdEncoding.DecodeString(r.Hash)
	if err1 != nil || err2 != nil || len(want) != keyLen {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, pw, salt, r.Iter, keyLen)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

// Calibrate wählt die Iterationszahl für etwa target Rechenzeit.
func Calibrate(target time.Duration) int {
	const probe = 20_000
	start := time.Now()
	_, _ = pbkdf2.Key(sha256.New, "kalibrierung", []byte("0123456789abcdef"), probe, keyLen)
	el := time.Since(start)
	if el <= 0 {
		return MaxIter
	}
	n := int(float64(probe) * float64(target) / float64(el))
	n = n / 1000 * 1000
	if n < MinIter {
		n = MinIter
	}
	if n > MaxIter {
		n = MaxIter
	}
	return n
}

// LoadRecord liest auth.json.
func LoadRecord(path string) (Record, error) {
	var r Record
	b, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return r, errors.New("auth.json ungültig")
	}
	return r, nil
}
