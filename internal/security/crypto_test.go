package security

import (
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
	h := HashPin("999999")
	if len(h) != 7+64 {
		t.Fatalf("unexpected hash length: %d (%s)", len(h), h)
	}
	if !VerifyPinMatch(h, "999999") {
		t.Fatal("expected PIN match")
	}
	if VerifyPinMatch(h, "123456") {
		t.Fatal("expected PIN mismatch")
	}
	// Legacy plaintext compatibility
	if !VerifyPinMatch("123456", "123456") {
		t.Fatal("expected legacy plaintext PIN match")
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
