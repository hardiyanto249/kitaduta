package security

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

const pinSalt = "PDZ_SALT_2026_V2_"

var (
	reNonDigits  = regexp.MustCompile(`\D`)
	reIndoWa     = regexp.MustCompile(`^628\d{8,12}$`)
	rePin6       = regexp.MustCompile(`^\d{6}$`)
	reWhitespace = regexp.MustCompile(`[\r\n\t]+`)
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
	clean := strings.TrimSpace(reWhitespace.ReplaceAllString(s, " "))
	if maxLen > 0 {
		runes := []rune(clean)
		if len(runes) > maxLen {
			return string(runes[:maxLen])
		}
	}
	return clean
}

// HashPin hashes a PIN using SHA-256 with the same salt and prefix as the GAS backend.
func HashPin(pin string) string {
	raw := strings.TrimSpace(pin)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "SHA256$") {
		return raw
	}
	sum := sha256.Sum256([]byte(pinSalt + raw))
	return "SHA256$" + hex.EncodeToString(sum[:])
}

func VerifyPinMatch(storedPin, inputPin string) bool {
	stored := strings.TrimSpace(storedPin)
	input := strings.TrimSpace(inputPin)
	if stored == "" || input == "" {
		return false
	}
	if strings.HasPrefix(stored, "SHA256$") {
		return stored == HashPin(input)
	}
	// Backward compatibility for legacy plaintext PINs
	return stored == input
}

// GenerateRandomPin returns a cryptographically random 6-digit PIN (100000-999999).
func GenerateRandomPin() string {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "123456"
	}
	return fmt.Sprintf("%06d", 100000+n.Int64())
}
