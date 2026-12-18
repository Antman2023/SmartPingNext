package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"smartping/src/g"
	"smartping/src/nettools"
)

func TestManualMTR(t *testing.T) {
	const ip = "2001:db8::1"
	req := httptest.NewRequest(http.MethodGet, "/api/mtr.json?t="+ip, nil)
	rec := httptest.NewRecorder()
	serveMTR(rec, req, ip, func(ctx context.Context, addr string, wait time.Duration, ttl, limit int) ([]nettools.Mtr, error) {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 50*time.Second || addr != ip || wait != time.Second || ttl != 32 || limit != 6 {
			t.Fatal("unexpected MTR limits")
		}
		return []nettools.Mtr{{Host: ip, Send: 10, Loss: 1, Avg: time.Millisecond}}, nil
	})
	var result struct {
		Status, IP string
		Mtr        []nettools.Mtr
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Status != "true" || result.IP != ip || len(result.Mtr) != 1 || result.Mtr[0].Avg != time.Millisecond {
		t.Fatalf("unexpected response %s", rec.Body)
	}
	ctx, cancel := context.WithCancel(req.Context())
	rec = httptest.NewRecorder()
	serveMTR(rec, req.WithContext(ctx), ip, func(ctx context.Context, _ string, _ time.Duration, _, _ int) ([]nettools.Mtr, error) {
		cancel()
		if ctx.Err() != context.Canceled {
			t.Fatal("probe not canceled")
		}
		return nil, ctx.Err()
	})
	cancel()
	if rec.Body.Len() != 0 || len(mtrSlots) != 0 {
		t.Fatal("canceled MTR wrote a response or leaked its slot")
	}
}

func TestManualMTRRouteAndProxy(t *testing.T) {
	withProxyConfig(g.Config{Port: 8899, Network: map[string]g.NetworkMember{"10.0.0.1": {Addr: "10.0.0.1"}}}, func() {
		const base = "http://10.0.0.1:8899/api/mtr.json"
		if _, err := validateProxyTarget(base + "?t=::1"); err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{"", "?t=::1&ttl=255"} {
			if _, err := validateProxyTarget(base + q); err == nil {
				t.Fatal("unexpected proxy target", q)
			}
		}
		mux := http.NewServeMux()
		configApiRoutes(mux)
		for i := 0; i < cap(mtrSlots); i++ {
			mtrSlots <- struct{}{}
			defer func() { <-mtrSlots }()
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mtr.json?t=::1", nil))
		if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
			t.Fatalf("unexpected response %d %s", rec.Code, rec.Body)
		}
	})
}
