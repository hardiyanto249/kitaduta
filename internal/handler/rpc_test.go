package handler

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsSecureRequest(t *testing.T) {
	reqHTTP := httptest.NewRequest(http.MethodPost, "http://localhost:8095/rpc/loginUser", nil)
	if isSecureRequest(reqHTTP) {
		t.Fatalf("expected plain HTTP request not to be secure")
	}

	reqTLS := httptest.NewRequest(http.MethodPost, "https://kitaduta.lazmitra.my.id/rpc/loginUser", nil)
	reqTLS.TLS = &tls.ConnectionState{}
	if !isSecureRequest(reqTLS) {
		t.Fatalf("expected TLS request to be secure")
	}

	reqProxied := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8095/rpc/loginUser", nil)
	reqProxied.Header.Set("X-Forwarded-Proto", "https")
	if !isSecureRequest(reqProxied) {
		t.Fatalf("expected X-Forwarded-Proto: https to be secure")
	}

	reqMultiProto := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8095/rpc/loginUser", nil)
	reqMultiProto.Header.Set("X-Forwarded-Proto", "https, http")
	if !isSecureRequest(reqMultiProto) {
		t.Fatalf("expected X-Forwarded-Proto: https, http to be secure")
	}
}

func TestSetAndClearSessionCookie(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8095/rpc/loginUser", nil)
	req.Header.Set("X-Forwarded-Proto", "https")

	rr := httptest.NewRecorder()
	setSessionCookie(rr, req, "tok-abc-123")
	cookies := rr.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected 1 cookie, got %d", len(cookies))
	}
	c := cookies[0]
	if c.Name != sessionCookieName || c.Value != "tok-abc-123" {
		t.Fatalf("unexpected cookie name/value: %s=%s", c.Name, c.Value)
	}
	if !c.HttpOnly || !c.Secure || c.Path != "/" || c.SameSite != http.SameSiteLaxMode || c.MaxAge <= 0 {
		t.Fatalf("unexpected cookie attributes: HttpOnly=%v Secure=%v Path=%s SameSite=%v MaxAge=%d", c.HttpOnly, c.Secure, c.Path, c.SameSite, c.MaxAge)
	}

	rrClear := httptest.NewRecorder()
	clearSessionCookie(rrClear, req)
	cleared := rrClear.Result().Cookies()
	if len(cleared) != 1 {
		t.Fatalf("expected 1 cleared cookie, got %d", len(cleared))
	}
	if cleared[0].Value != "" || cleared[0].MaxAge >= 0 || !cleared[0].HttpOnly {
		t.Fatalf("expected expired HttpOnly cookie, got Value=%q MaxAge=%d HttpOnly=%v", cleared[0].Value, cleared[0].MaxAge, cleared[0].HttpOnly)
	}
}

func TestResolveRPCToken(t *testing.T) {
	reqWithCookie := httptest.NewRequest(http.MethodPost, "http://localhost:8095/rpc/getAdminDashboardData", nil)
	reqWithCookie.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "cookie-tok-1"})

	// 1. Sentinel token in args[0] resolves from HttpOnly cookie
	tok, fromCookie := resolveRPCToken(reqWithCookie, []json.RawMessage{json.RawMessage(`"__cookie__"`)})
	if tok != "cookie-tok-1" || !fromCookie {
		t.Fatalf("expected cookie token for sentinel arg, got (%q, %v)", tok, fromCookie)
	}

	// 2. Empty args resolves from HttpOnly cookie
	tok, fromCookie = resolveRPCToken(reqWithCookie, nil)
	if tok != "cookie-tok-1" || !fromCookie {
		t.Fatalf("expected cookie token for empty args, got (%q, %v)", tok, fromCookie)
	}

	// 3. Explicit token in args[0] remains supported for backward compatibility
	tok, fromCookie = resolveRPCToken(reqWithCookie, []json.RawMessage{json.RawMessage(`"explicit-tok-2"`)})
	if tok != "explicit-tok-2" || fromCookie {
		t.Fatalf("expected explicit token to take precedence, got (%q, %v)", tok, fromCookie)
	}

	// 4. No cookie and no arg returns empty
	reqNoCookie := httptest.NewRequest(http.MethodPost, "http://localhost:8095/rpc/restoreSession", nil)
	tok, fromCookie = resolveRPCToken(reqNoCookie, nil)
	if tok != "" || fromCookie {
		t.Fatalf("expected empty token, got (%q, %v)", tok, fromCookie)
	}
}

func TestRestoreSessionRPCWithoutCookie(t *testing.T) {
	h := New(nil, "./web", "./uploads")
	router := h.Routes()

	req := httptest.NewRequest(http.MethodPost, "/rpc/restoreSession", bytes.NewBufferString(`{"args":[]}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}
	if auth, _ := resp.Result["authenticated"].(bool); auth {
		t.Fatalf("expected authenticated=false without cookie")
	}
}
