package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/middleware"
)

func TestTrustedClientIP_UntrustedPeerIgnoresSpoofedHeaders(t *testing.T) {
	var resolved string
	handler := middleware.TrustedClientIP([]string{"127.0.0.1/32"})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resolved = middleware.GetClientIP(r)
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "198.51.100.25:43210"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	req.Header.Set("X-Real-IP", "5.6.7.8")
	req.Header.Set("CF-Connecting-IP", "9.9.9.9")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if resolved != "198.51.100.25" {
		t.Fatalf("expected peer IP 198.51.100.25 when peer is untrusted, got %q", resolved)
	}
	if req.RemoteAddr != "198.51.100.25:43210" {
		t.Fatalf("expected r.RemoteAddr to remain unmutated, got %q", req.RemoteAddr)
	}
}

func TestTrustedClientIP_EmptyTrustedProxiesIgnoresAllHeaders(t *testing.T) {
	var resolved string
	handler := middleware.TrustedClientIP(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resolved = middleware.GetClientIP(r)
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:50000"
	req.Header.Set("X-Forwarded-For", "203.0.113.1")
	req.Header.Set("CF-Connecting-IP", "203.0.113.2")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if resolved != "127.0.0.1" {
		t.Fatalf("expected peer IP 127.0.0.1 when trusted proxies list is empty, got %q", resolved)
	}
}

func TestTrustedClientIP_TrustedProxyExtractsRightmostUntrustedAndCF(t *testing.T) {
	var resolved string
	handler := middleware.TrustedClientIP([]string{"172.16.0.0/12", "10.0.0.5"})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resolved = middleware.GetClientIP(r)
		w.WriteHeader(http.StatusOK)
	}))

	// 1. Rightmost untrusted IP in X-Forwarded-For when peer is trusted proxy
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "172.18.0.2:41234"
	req.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.77, 10.0.0.5")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if resolved != "203.0.113.77" {
		t.Fatalf("expected rightmost untrusted XFF IP 203.0.113.77, got %q", resolved)
	}

	// 2. CF-Connecting-IP prioritized when peer is trusted proxy
	reqCF := httptest.NewRequest(http.MethodGet, "/", nil)
	reqCF.RemoteAddr = "10.0.0.5:443"
	reqCF.Header.Set("CF-Connecting-IP", "198.51.100.88")
	reqCF.Header.Set("X-Forwarded-For", "1.1.1.1")
	recCF := httptest.NewRecorder()
	handler.ServeHTTP(recCF, reqCF)

	if resolved != "198.51.100.88" {
		t.Fatalf("expected CF-Connecting-IP 198.51.100.88, got %q", resolved)
	}

	// 3. Invalid X-Forwarded-For falls back to peer IP
	reqBad := httptest.NewRequest(http.MethodGet, "/", nil)
	reqBad.RemoteAddr = "10.0.0.5:443"
	reqBad.Header.Set("X-Forwarded-For", "not-an-ip")
	recBad := httptest.NewRecorder()
	handler.ServeHTTP(recBad, reqBad)

	if resolved != "10.0.0.5" {
		t.Fatalf("expected fallback to peer IP 10.0.0.5 on malformed header, got %q", resolved)
	}
}
