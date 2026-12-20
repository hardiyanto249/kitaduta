package security

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

const (
	legacyPinSalt   = "PDZ_SALT_2026_V2_"
	pbkdf2Iter      = 210000
	pbkdf2SaltBytes = 16
	pbkdf2KeyBytes  = 32
)

var (
	reNonDigits  = regexp.MustCompile(`\D`)
	reIndoWa     = regexp.MustCompile(`^628\d{8,12}$`)
	rePin6       = regexp.MustCompile(`^\d{6}$`)
	reWhitespace = regexp.MustCompile(`[\r\n\t]+`)
	reHTMLTags   = regexp.MustCompile(`<[^>]*>`)
)

func NormalizeWa(wa string) string {
	clean := reNonDigits.ReplaceAllString(strings.TrimSpace(wa), "")
	if strings.HasPrefix(clean, "0") {
		clean = "62" + clean[1:]
	}
	return clean
}

func IsValidIndoWa(wa string) bool {
	return reIndoWa.MatchString(NormalizeWa(wa))
}

func IsValidPin(pin string) bool {
	return rePin6.MatchString(strings.TrimSpace(pin))
}

func SanitizeText(s string, maxLen int) string {
	clean := reHTMLTags.ReplaceAllString(s, "")
	clean = strings.TrimSpace(reWhitespace.ReplaceAllString(clean, " "))
	if maxLen > 0 {
		runes := []rune(clean)
		if len(runes) > maxLen {
			return string(runes[:maxLen])
		}
	}
	return clean
}

// IsStrongPinHash reports whether storedPin already uses the strong PBKDF2 format.
func IsStrongPinHash(storedPin string) bool {
	return strings.HasPrefix(strings.TrimSpace(storedPin), "PBKDF2$")
}

func legacyHashPin(raw string) string {
	sum := sha256.Sum256([]byte(legacyPinSalt + raw))
	return "SHA256$" + hex.EncodeToString(sum[:])
}

// HashPin hashes a PIN using PBKDF2-HMAC-SHA256 with a per-user random 128-bit salt.
// Already-hashed PBKDF2$ strings are returned as-is.
func HashPin(pin string) string {
	raw := strings.TrimSpace(pin)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "PBKDF2$") {
		return raw
	}
	salt := make([]byte, pbkdf2SaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return legacyHashPin(raw)
	}
	dk, err := pbkdf2.Key(sha256.New, raw, salt, pbkdf2Iter, pbkdf2KeyBytes)
	if err != nil {
		return legacyHashPin(raw)
	}
	return fmt.Sprintf("PBKDF2$%d$%s$%s", pbkdf2Iter, hex.EncodeToString(salt), hex.EncodeToString(dk))
}

func constantTimeEqualStr(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func VerifyPinMatch(storedPin, inputPin string) bool {
	stored := strings.TrimSpace(storedPin)
	input := strings.TrimSpace(inputPin)
	if stored == "" || input == "" {
		return false
	}
	if strings.HasPrefix(stored, "PBKDF2$") {
		parts := strings.Split(stored, "$")
		if len(parts) != 4 {
			return false
		}
		iter, err := strconv.Atoi(parts[1])
		if err != nil || iter < 10000 || iter > 5000000 {
			return false
		}
		salt, err := hex.DecodeString(parts[2])
		if err != nil || len(salt) == 0 {
			return false
		}
		expected, err := hex.DecodeString(parts[3])
		if err != nil || len(expected) == 0 {
			return false
		}
		dk, err := pbkdf2.Key(sha256.New, input, salt, iter, len(expected))
		if err != nil {
			return false
		}
		return subtle.ConstantTimeCompare(dk, expected) == 1
	}
	if strings.HasPrefix(stored, "SHA256$") {
		return constantTimeEqualStr(stored, legacyHashPin(input))
	}
	// Backward compatibility for legacy plaintext PINs
	return constantTimeEqualStr(stored, input)
}

// GenerateRandomPin returns a cryptographically random 6-digit PIN (100000-999999).
func GenerateRandomPin() string {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "123456"
	}
	return fmt.Sprintf("%06d", 100000+n.Int64())
}
