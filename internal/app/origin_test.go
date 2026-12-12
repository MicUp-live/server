package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"micup.live/server/internal/config"
	"micup.live/server/internal/store"
)

const (
	testOriginSecret = "origin-verify-test-secret-with-32-plus-bytes"
	testEdgeAddr     = "130.176.0.10:443"
	testEdgeIP       = "130.176.0.10"
	testViewerIP     = "198.51.100.10"
)

type recordedLimit struct {
	scope string
	key   string
	limit int
}

// denyAllRateLimits records every bucket the router consults and rejects the
// request, so a route's limiter is observable without running its handler.
type denyAllRateLimits struct {
	mu    sync.Mutex
	calls []recordedLimit
}

func (d *denyAllRateLimits) Allow(_ context.Context, scope, key string, limit int, window time.Duration) (store.RateLimitResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls = append(d.calls, recordedLimit{scope: scope, key: key, limit: limit})
	return store.RateLimitResult{Allowed: false, Limit: limit, ResetAt: time.Now().Add(window)}, nil
}

func (d *denyAllRateLimits) last(t *testing.T) recordedLimit {
	t.Helper()
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.calls) == 0 {
		t.Fatal("no rate limit bucket was consulted")
	}
	return d.calls[len(d.calls)-1]
}

func newOriginRouter(t *testing.T, mode string, rateLimits store.RateLimitStore) http.Handler {
	t.Helper()
	router, err := NewRouter(config.Config{
		Environment:        config.Development,
		Port:               "8080",
		AuthSecret:         "test-signing-secret-with-at-least-32-bytes",
		AllowedOrigins:     []string{"https://micup.live"},
		OriginVerifySecret: testOriginSecret,
		OriginVerifyMode:   mode,
	}, Dependencies{RateLimits: rateLimits})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}
	return router
}

func edgeRequest(method, path, secret, viewer string) *http.Request {
	req := httptest.NewRequest(method, path, nil)
	req.RemoteAddr = testEdgeAddr
	if secret != "" {
		req.Header.Set(originVerifyHeader, secret)
	}
	if viewer != "" {
		req.Header.Set(viewerAddressHeader, viewer)
	}
	return req
}

func TestViewerAddressIP(t *testing.T) {
	tests := map[string]string{
		"198.51.100.10:46532":         testViewerIP,
		" 198.51.100.10:46532 ":       testViewerIP,
		testViewerIP:                  testViewerIP,
		"[2001:db8::1]:443":           "2001:db8::1",
		"2001:db8::1:46532":           "2001:db8::1",
		"2001:DB8:0:0:0:0:0:1:443":    "2001:db8::1",
		"2001:db8::1":                 "2001:db8::1",
		"::ffff:198.51.100.10:443":    testViewerIP,
		"":                            "",
		"not-an-ip:443":               "",
		"198.51.100.10:443, 10.0.0.1": "",
		"999.1.1.1:443":               "",
		"[2001:db8::1:1234]":          "2001:db8::1:1234",
		"198.51.100.10:0":             "",
		"198.51.100.10:99999":         "",
		"[2001:db8::1]:0":             "",
		"[2001:db8::1]:65536":         "",
		"2001:db8::1:0":               "2001:db8::1:0",
		"2001:db8::1:65535":           "2001:db8::1",
	}
	for value, want := range tests {
		if got := viewerAddressIP(value); got != want {
			t.Errorf("viewerAddressIP(%q) = %q; want %q", value, got, want)
		}
	}
}

func TestClientIPTrustsViewerAddressOnlyWithOriginSecret(t *testing.T) {
	tests := []struct {
		name   string
		secret string
		viewer string
		want   string
	}{
		{"verified IPv4 viewer", testOriginSecret, "198.51.100.10:46532", testViewerIP},
		{"verified IPv6 viewer", testOriginSecret, "2001:db8:1:2::7:51000", "2001:db8:1:2::/64"},
		{"verified bracketed IPv6 viewer", testOriginSecret, "[2001:db8:1:2::7]:51000", "2001:db8:1:2::/64"},
		{"verified but malformed viewer falls back to peer", testOriginSecret, "garbage", testEdgeIP},
		{"forged viewer without secret", "", "198.51.100.10:46532", testEdgeIP},
		{"forged viewer with wrong secret", "wrong-secret-of-a-similar-length-000000", "198.51.100.10:46532", testEdgeIP},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			limits := &denyAllRateLimits{}
			router := newOriginRouter(t, config.OriginVerifyReport, limits)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, edgeRequest(http.MethodPost, "/api/v1/auth/login", tt.secret, tt.viewer))
			if rec.Code != http.StatusTooManyRequests {
				t.Fatalf("status = %d; want 429 from the auth limiter", rec.Code)
			}
			if got := limits.last(t).key; got != tt.want {
				t.Fatalf("rate limit key = %q; want %q", got, tt.want)
			}
		})
	}
}

func TestViewersBehindOneEdgeGetSeparateBuckets(t *testing.T) {
	router := newOriginRouter(t, config.OriginVerifyReport, nil)
	send := func(viewer string) int {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, edgeRequest(http.MethodGet, "/api/v1/join/ZZZZ", testOriginSecret, viewer))
		return rec.Code
	}
	for i := 0; i < joinLookupLimitPerMinute; i++ {
		if code := send("198.51.100.10:1000"); code == http.StatusTooManyRequests {
			t.Fatalf("request %d from the first viewer was rate limited early", i+1)
		}
	}
	if code := send("198.51.100.10:1001"); code != http.StatusTooManyRequests {
		t.Fatalf("first viewer over its limit got %d; want 429", code)
	}
	if code := send("198.51.100.20:1000"); code == http.StatusTooManyRequests {
		t.Fatal("a second viewer through the same edge shared the first viewer's bucket")
	}
}

func TestOriginGuardEnforceMode(t *testing.T) {
	router := newOriginRouter(t, config.OriginVerifyEnforce, nil)
	tests := []struct {
		name   string
		path   string
		secret string
		want   int
	}{
		{"direct call without secret", "/api/v1/healthz", "", http.StatusForbidden},
		{"direct call with wrong secret", "/api/v1/healthz", "nope", http.StatusForbidden},
		{"call through CloudFront", "/api/v1/healthz", testOriginSecret, http.StatusNoContent},
		{"execute-api health check stays open", "/healthz", "", http.StatusNoContent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, edgeRequest(http.MethodGet, tt.path, tt.secret, ""))
			if rec.Code != tt.want {
				t.Fatalf("status = %d; want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestOriginGuardReportModeServesUnverifiedRequests(t *testing.T) {
	rec := httptest.NewRecorder()
	newOriginRouter(t, config.OriginVerifyReport, nil).ServeHTTP(rec, edgeRequest(http.MethodGet, "/api/v1/healthz", "", ""))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d; want 204 in report mode", rec.Code)
	}
}

func TestOriginGuardWithoutSecretNeverVerifies(t *testing.T) {
	guard := newOriginGuard(config.Config{})
	var verified bool
	handler := guard.mark(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		verified = originVerified(r.Context())
	}))
	handler.ServeHTTP(httptest.NewRecorder(), edgeRequest(http.MethodGet, "/api/v1/healthz", "", testViewerIP+":1"))
	if verified {
		t.Fatal("an empty configured secret must not verify a request without the header")
	}
}

func TestOriginGuardStripsSecretHeader(t *testing.T) {
	guard := newOriginGuard(config.Config{OriginVerifySecret: testOriginSecret})
	var seen string
	var verified bool
	handler := guard.mark(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = r.Header.Get(originVerifyHeader)
		verified = originVerified(r.Context())
	}))
	handler.ServeHTTP(httptest.NewRecorder(), edgeRequest(http.MethodGet, "/api/v1/healthz", testOriginSecret, ""))
	if !verified {
		t.Fatal("request with the origin secret was not marked verified")
	}
	if seen != "" {
		t.Fatal("origin secret header reached the handler")
	}
}

func TestRouteRateLimiterWiring(t *testing.T) {
	const viewer = "203.0.113.7"
	tests := []struct {
		method string
		path   string
		want   recordedLimit
	}{
		{http.MethodPost, "/api/v1/auth/login", recordedLimit{"auth", viewer, 10}},
		{http.MethodGet, "/api/v1/songbook-invitations/preview?token=x", recordedLimit{"invite", viewer, 10}},
		{http.MethodPost, "/api/v1/songbook-invitations/accept", recordedLimit{"invite", viewer, 10}},
		{http.MethodPost, "/api/v1/events/ev-1/kiosk/verify-pin", recordedLimit{"kiosk-pin", "ev-1", kioskPINLimitPerMinute}},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			limits := &denyAllRateLimits{}
			router := newOriginRouter(t, config.OriginVerifyReport, limits)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, edgeRequest(tt.method, tt.path, testOriginSecret, viewer+":4000"))
			if rec.Code != http.StatusTooManyRequests {
				t.Fatalf("status = %d; want 429", rec.Code)
			}
			if got := limits.last(t); got != tt.want {
				t.Fatalf("bucket = %+v; want %+v", got, tt.want)
			}
		})
	}
}

func TestRouteLimitersInMemoryScopesSkipDistributedStore(t *testing.T) {
	limits := &denyAllRateLimits{}
	routeLimits := newRouteLimiters(config.Config{AuthRateLimit: 10, PublicRequestLimit: 2}, limits)
	okHandler := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}

	cases := []struct {
		name      string
		handler   http.HandlerFunc
		method    string
		path      string
		wantLimit string
	}{
		{"refresh", routeLimits.refresh(okHandler), http.MethodPost, "/api/v1/auth/refresh", "30"},
		{"join", routeLimits.join(okHandler), http.MethodGet, "/api/v1/join/ABCD", "60"},
		{"request", routeLimits.request(okHandler), http.MethodPost, "/api/v1/events/ev-1/requests", "2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.RemoteAddr = "203.0.113.7:4000"
			rec := httptest.NewRecorder()
			tc.handler(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d; want 200", rec.Code)
			}
			if got := rec.Header().Get("RateLimit-Limit"); got != tc.wantLimit {
				t.Fatalf("RateLimit-Limit = %q; want %q", got, tc.wantLimit)
			}
		})
	}
	if len(limits.calls) != 0 {
		t.Fatalf("expected in-memory scopes to skip distributed store, got %+v", limits.calls)
	}
}

func TestEventRateKeysFoldEventIDCaseAndSpace(t *testing.T) {
	mux := http.NewServeMux()
	var pinKeys, requestKeys []string
	mux.HandleFunc("POST /api/v1/events/{id}/kiosk/verify-pin", func(_ http.ResponseWriter, r *http.Request) {
		pinKeys = append(pinKeys, eventRateKey(r))
	})
	mux.HandleFunc("POST /api/v1/events/{id}/requests", func(_ http.ResponseWriter, r *http.Request) {
		requestKeys = append(requestKeys, eventClientRateKey(r))
	})
	for _, id := range []string{"omalley", "OMALLEY", "%20OmAlLeY%20"} {
		for _, route := range []string{"kiosk/verify-pin", "requests"} {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/events/"+id+"/"+route, nil)
			req.RemoteAddr = "203.0.113.7:4000"
			mux.ServeHTTP(httptest.NewRecorder(), req)
		}
	}
	for _, key := range pinKeys {
		if key != "omalley" {
			t.Errorf("kiosk PIN key = %q; want %q", key, "omalley")
		}
	}
	for _, key := range requestKeys {
		if key != "omalley|203.0.113.7" {
			t.Errorf("request key = %q; want %q", key, "omalley|203.0.113.7")
		}
	}
	if len(pinKeys) != 3 || len(requestKeys) != 3 {
		t.Fatalf("collected %d PIN keys and %d request keys; want 3 each", len(pinKeys), len(requestKeys))
	}
}

func TestEmailVerificationConfirmIsRateLimited(t *testing.T) {
	limits := &denyAllRateLimits{}
	router := newOriginRouter(t, config.OriginVerifyReport, limits)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, edgeRequest(http.MethodPost, "/api/v1/auth/verify-email/confirm", testOriginSecret, "203.0.113.7:4000"))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d; want 429", rec.Code)
	}
	if got, want := limits.last(t), (recordedLimit{"auth", "203.0.113.7", 10}); got != want {
		t.Fatalf("bucket = %+v; want %+v", got, want)
	}
}
