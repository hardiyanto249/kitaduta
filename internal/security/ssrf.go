package security

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// AllowLoopbackForTesting can be enabled only inside unit tests that use httptest.NewServer.
var AllowLoopbackForTesting = false

func isDisallowedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if AllowLoopbackForTesting && ip.IsLoopback() {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	// Block CGNAT 100.64.0.0/10 (RFC 6598)
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
	}
	return false
}

// ValidateExternalURL validates that rawURL is a safe external http/https URL
// and does not target localhost, private networks, or cloud metadata endpoints (SSRF protection).
func ValidateExternalURL(rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("format URL tidak valid: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return errors.New("skema URL harus http:// atau https://")
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return errors.New("hostname URL tidak boleh kosong")
	}
	if !AllowLoopbackForTesting {
		if host == "localhost" || strings.HasSuffix(host, ".localhost") ||
			strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") ||
			host == "metadata.google.internal" {
			return errors.New("URL tidak diizinkan mengarah ke host internal/lokal (proteksi SSRF)")
		}
	}

	if ip := net.ParseIP(host); ip != nil {
		if isDisallowedIP(ip) {
			return errors.New("URL tidak diizinkan mengarah ke alamat IP lokal/privat (proteksi SSRF)")
		}
		return nil
	}

	// Best-effort DNS check at validation time (dial-time check enforces again against DNS rebinding)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err == nil {
		for _, ipAddr := range ips {
			if isDisallowedIP(ipAddr.IP) {
				return errors.New("hostname URL mengarah ke alamat IP lokal/privat (proteksi SSRF)")
			}
		}
	}
	return nil
}

// NewSafeHTTPClient returns an http.Client whose DialContext blocks connections
// to loopback, private, link-local, or metadata IP addresses (prevents DNS rebinding SSRF).
func NewSafeHTTPClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	transport := &http.Transport{
		Proxy: nil, // prevent proxy-based SSRF bypass
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			var allowedIP net.IP
			for _, ipAddr := range ips {
				if isDisallowedIP(ipAddr.IP) {
					return nil, fmt.Errorf("koneksi diblokir ke alamat IP internal/privat %s (proteksi SSRF)", ipAddr.IP.String())
				}
				if allowedIP == nil {
					allowedIP = ipAddr.IP
				}
			}
			if allowedIP == nil {
				return nil, errors.New("tidak ada alamat IP publik yang valid")
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(allowedIP.String(), port))
		},
		MaxIdleConns:        20,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("terlalu banyak redirect")
			}
			return ValidateExternalURL(req.URL.String())
		},
	}
}
