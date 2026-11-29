package middleware

import (
	"context"
	"net"
	"net/http"
	"strings"
)

const ClientIPContextKey contextKey = "client_ip"

type trustedProxyMatcher struct {
	nets []*net.IPNet
	ips  []net.IP
}

func newTrustedProxyMatcher(cidrsOrIPs []string) *trustedProxyMatcher {
	m := &trustedProxyMatcher{}
	for _, entry := range cidrsOrIPs {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}
		if _, ipNet, err := net.ParseCIDR(trimmed); err == nil {
			m.nets = append(m.nets, ipNet)
			continue
		}
		if ip := net.ParseIP(trimmed); ip != nil {
			m.ips = append(m.ips, ip)
		}
	}
	return m
}

func (m *trustedProxyMatcher) contains(ip net.IP) bool {
	if ip == nil {
		return false
	}
	for _, n := range m.nets {
		if n.Contains(ip) {
			return true
		}
	}
	for _, trusted := range m.ips {
		if trusted.Equal(ip) {
			return true
		}
	}
	return false
}

// TrustedClientIP resolves the client IP without trusting forwarding headers from untrusted peers,
// storing the resolved IP in the request context without mutating r.RemoteAddr.
func TrustedClientIP(trustedProxies []string) func(http.Handler) http.Handler {
	matcher := newTrustedProxyMatcher(trustedProxies)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := resolveClientIP(r, matcher)
			ctx := context.WithValue(r.Context(), ClientIPContextKey, ip)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// GetClientIP returns the client IP resolved by TrustedClientIP, or falls back to r.RemoteAddr.
func GetClientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	if val := r.Context().Value(ClientIPContextKey); val != nil {
		if ip, ok := val.(string); ok && ip != "" {
			return ip
		}
	}
	return extractRemoteIP(r.RemoteAddr)
}

func resolveClientIP(r *http.Request, matcher *trustedProxyMatcher) string {
	peerStr := extractRemoteIP(r.RemoteAddr)
	peerIP := net.ParseIP(peerStr)
	if peerIP == nil || matcher == nil || !matcher.contains(peerIP) {
		return peerStr
	}

	if cfIP := parseValidIP(r.Header.Get("CF-Connecting-IP")); cfIP != nil {
		return cfIP.String()
	}

	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		var firstValid net.IP
		for i := len(parts) - 1; i >= 0; i-- {
			candidate := parseValidIP(parts[i])
			if candidate == nil {
				continue
			}
			firstValid = candidate
			if !matcher.contains(candidate) {
				return candidate.String()
			}
		}
		if firstValid != nil {
			return firstValid.String()
		}
	}

	if realIP := parseValidIP(r.Header.Get("X-Real-IP")); realIP != nil {
		return realIP.String()
	}

	return peerStr
}

func extractRemoteIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		return strings.TrimSpace(host)
	}
	return strings.TrimSpace(remoteAddr)
}

func parseValidIP(raw string) net.IP {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if host, _, err := net.SplitHostPort(trimmed); err == nil {
		trimmed = host
	}
	return net.ParseIP(trimmed)
}
