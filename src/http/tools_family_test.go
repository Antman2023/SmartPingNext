package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"smartping/src/g"
)

func TestToolFamilyRoutes(t *testing.T) {
	withProxyConfig(g.Config{Port: 8899, Network: map[string]g.NetworkMember{"10.0.0.1": {Addr: "10.0.0.1"}}}, func() {
		mux := http.NewServeMux()
		configApiRoutes(mux)
		for _, path := range []string{"/api/tools.json", "/api/mtr.json"} {
			for _, tc := range []struct {
				query, message string
				allowed        bool
			}{
				{"?t=::1&family=v4", "Unable to resolve destination host (IPv4)", true},
				{"?t=127.0.0.1&family=v6", "Unable to resolve destination host (IPv6)", true},
				{"?t=::1&family=foo", "Invalid target family", false},
				{"?t=::1&family=v4&family=v6", "Invalid target family", false},
			} {
				_, err := validateProxyTarget("http://10.0.0.1:8899" + path + tc.query)
				if (err == nil) != tc.allowed {
					t.Fatalf("proxy %s: %v", tc.query, err)
				}
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+tc.query, nil))
				var response g.ToolsRes
				if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || response.Status != "false" || response.Error != tc.message {
					t.Fatalf("%s%s: %s", path, tc.query, rec.Body)
				}
			}
		}
	})
}

func TestToolFamilyLiterals(t *testing.T) {
	for family, target := range map[string]string{"v6": "2001:db8::1", "v4": "192.0.2.1", "auto": "::1", "": "127.0.0.1"} {
		addr, err := resolveToolFamily(context.Background(), target, family)
		if err != nil || addr.String() != target {
			t.Fatalf("%s: %v %v", family, addr, err)
		}
	}
}
