package security

import (
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNormalizeAndValidateWa(t *testing.T) {
	if got := NormalizeWa("0812-3456-7890"); got != "6281234567890" {
		t.Fatalf("expected 6281234567890, got %s", got)
	}
	if !IsValidIndoWa("081234567890") {
		t.Fatal("expected valid indo WA")
	}
	if IsValidIndoWa("abc123") {
		t.Fatal("expected invalid indo WA")
	}
}

func TestHashAndVerifyPin(t *testing.T) {
	h1 := HashPin("999999")
	h2 := HashPin("999999")
	if !IsStrongPinHash(h1) || !strings.HasPrefix(h1, "PBKDF2$") {
		t.Fatalf("expected PBKDF2$ hash format, got %s", h1)
	}
	if h1 == h2 {
		t.Fatalf("expected unique per-user random salt, got identical hashes: %s", h1)
	}
	if !VerifyPinMatch(h1, "999999") || !VerifyPinMatch(h2, "999999") {
		t.Fatal("expected PBKDF2 PIN match")
	}
	if VerifyPinMatch(h1, "123456") {
		t.Fatal("expected PIN mismatch")
	}
	// Legacy SHA256$ backward compatibility
	legacy := legacyHashPin("999999")
	if IsStrongPinHash(legacy) {
		t.Fatal("legacy SHA256$ hash must not be treated as strong hash")
	}
	if !VerifyPinMatch(legacy, "999999") {
		t.Fatal("expected legacy SHA256$ PIN match")
	}
	if VerifyPinMatch(legacy, "000000") {
		t.Fatal("expected legacy SHA256$ PIN mismatch")
	}
	// Legacy plaintext compatibility
	if !VerifyPinMatch("123456", "123456") {
		t.Fatal("expected legacy plaintext PIN match")
	}
}

func TestValidateExternalURL_SSRF(t *testing.T) {
	blocked := []string{
		"http://127.0.0.1:8095/health",
		"http://localhost:5432/",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.1/admin",
		"http://192.168.1.1/status",
		"http://172.16.0.10/internal",
		"http://[::1]:8080/",
		"http://metadata.google.internal/computeMetadata/v1/",
		"file:///etc/passwd",
		"ftp://example.com/file",
	}
	for _, u := range blocked {
		if err := ValidateExternalURL(u); err == nil {
			t.Fatalf("expected SSRF URL to be blocked: %s", u)
		}
	}
	if err := ValidateExternalURL(""); err != nil {
		t.Fatalf("empty URL should be allowed, got: %v", err)
	}
	if err := ValidateExternalURL("https://8.8.8.8/webhook"); err != nil {
		t.Fatalf("public IP HTTPS URL should be allowed, got: %v", err)
	}
}

func TestRateLimiter(t *testing.T) {
	rl := NewRateLimiter()
	for i := 0; i < 5; i++ {
		if !rl.Allow("TEST", "6281234567890", 5, time.Minute) {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
	}
	if rl.Allow("TEST", "6281234567890", 5, time.Minute) {
		t.Fatal("6th attempt should be blocked")
	}
}

func TestRateLimiterConcurrent(t *testing.T) {
	rl := NewRateLimiter()
	var wg sync.WaitGroup
	allowed := int32(0)
	var mu sync.Mutex

	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if rl.Allow("CONC", "628999999999", 10, time.Minute) {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if allowed != 10 {
		t.Fatalf("expected exactly 10 allowed under 100 goroutines, got %d", allowed)
	}
}

func BenchmarkHashPin(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = HashPin("999999")
	}
}

func BenchmarkRateLimiterAllow(b *testing.B) {
	rl := NewRateLimiter()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_ = rl.Allow("BENCH", "6281234567890", 1000000, time.Minute)
		}
	})
}
