package app

import (
	"context"
	"crypto/subtle"
	"net"
	"net/http"
	"strconv"
	"strings"

	"micup.live/server/internal/config"
)

const (
	// originVerifyHeader carries the shared secret that the CloudFront
	// viewer-request function on /api/* copies from its KeyValueStore.
	originVerifyHeader = "X-Origin-Verify"
	// viewerAddressHeader is set by CloudFront (origin request policy) to the
	// viewer's "ip:port"; CloudFront overwrites any value the client sends.
	viewerAddressHeader = "CloudFront-Viewer-Address"
)

type originVerifiedKey struct{}

// originGuard decides whether a request came through CloudFront. Only those
// requests may use CloudFront-Viewer-Address as the client IP: on the public
// execute-api endpoint a caller can send any header it likes.
type originGuard struct {
	secret  []byte
	enforce bool
}

func newOriginGuard(cfg config.Config) originGuard {
	return originGuard{
		secret:  []byte(cfg.OriginVerifySecret),
		enforce: cfg.OriginVerifyMode == config.OriginVerifyEnforce,
	}
}

// mark records the verification result in the request context and removes
// the secret so no handler, log line, or proxied call can see it.
func (g originGuard) mark(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		presented := r.Header.Get(originVerifyHeader)
		r.Header.Del(originVerifyHeader)
		verified := len(g.secret) > 0 && subtle.ConstantTimeCompare([]byte(presented), g.secret) == 1
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), originVerifiedKey{}, verified)))
	})
}

// require rejects unverified requests in enforce mode. /healthz stays open so
// the execute-api endpoint can still be health-checked directly.
func (g originGuard) require(next http.Handler) http.Handler {
	if !g.enforce {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !originVerified(r.Context()) && r.URL.Path != "/healthz" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"forbidden","message":"requests must go through the MicUp.live site"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func originVerified(ctx context.Context) bool {
	verified, _ := ctx.Value(originVerifiedKey{}).(bool)
	return verified
}

// clientIP returns the viewer address CloudFront reported when the request
// carried the origin secret, and otherwise the peer address.
//
// In production, aws-lambda-go-api-proxy sets RemoteAddr from API Gateway's
// requestContext.http.sourceIp, which behind CloudFront is an edge server.
// X-Forwarded-For and X-Real-IP are always ignored: CloudFront appends to a
// caller-supplied X-Forwarded-For, so any position in it can be forged.
func clientIP(r *http.Request) string {
	if originVerified(r.Context()) {
		if ip := viewerAddressIP(r.Header.Get(viewerAddressHeader)); ip != "" {
			return ip
		}
	}
	return peerIP(r.RemoteAddr)
}

func peerIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil && host != "" {
		if ip := canonicalIP(host); ip != "" {
			return ip
		}
	}
	if ip := canonicalIP(remoteAddr); ip != "" {
		return ip
	}
	if remoteAddr == "" {
		return "127.0.0.1"
	}
	return remoteAddr
}

// viewerAddressIP strips the port from a CloudFront-Viewer-Address value.
// IPv4 arrives as "198.51.100.10:46532". IPv6 arrives unbracketed
// ("2001:db8::1:46532"), which is ambiguous: "2001:db8::1:1234" is also a
// valid address. CloudFront always appends the port, so the port is split
// off unless the value is bracketed without one ("[2001:db8::1]").
func viewerAddressIP(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if host, port, err := net.SplitHostPort(value); err == nil {
		if !isPort(port) {
			return ""
		}
		return canonicalIP(host)
	}
	if strings.HasPrefix(value, "[") {
		return canonicalIP(value)
	}
	if i := strings.LastIndexByte(value, ':'); i > 0 && isPort(value[i+1:]) {
		if ip := canonicalIP(value[:i]); ip != "" {
			return ip
		}
	}
	return canonicalIP(value)
}

func isPort(value string) bool {
	port, err := strconv.Atoi(value)
	return err == nil && port >= 1 && port <= 65535
}

func canonicalIP(value string) string {
	ip := net.ParseIP(strings.Trim(value, "[]"))
	if ip == nil {
		return ""
	}
	return ip.String()
}

// clientRateKey buckets IPv6 clients by /64, the smallest block a single
// subscriber is normally assigned, so rotating addresses inside one network
// does not mint fresh rate-limit buckets.
func clientRateKey(r *http.Request) string {
	client := clientIP(r)
	ip := net.ParseIP(client)
	if ip == nil || ip.To4() != nil {
		return client
	}
	return (&net.IPNet{IP: ip.Mask(net.CIDRMask(64, 128)), Mask: net.CIDRMask(64, 128)}).String()
}
