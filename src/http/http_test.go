package http

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"smartping/src/g"
	"strings"
	"testing"
	"time"
)

func cloneBoolMap(in map[string]bool) map[string]bool {
	if in == nil {
		return nil
	}
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func withAuthMaps(userMap map[string]bool, agentMap map[string]bool, fn func()) {
	g.AuthIpLock.Lock()
	oldUser := cloneBoolMap(g.AuthUserIpMap)
	oldAgent := cloneBoolMap(g.AuthAgentIpMap)
	g.AuthUserIpMap = cloneBoolMap(userMap)
	g.AuthAgentIpMap = cloneBoolMap(agentMap)
	g.AuthIpLock.Unlock()

	defer func() {
		g.AuthIpLock.Lock()
		g.AuthUserIpMap = oldUser
		g.AuthAgentIpMap = oldAgent
		g.AuthIpLock.Unlock()
	}()

	fn()
}

func TestParseRemoteIP(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "ipv4 hostport", in: "127.0.0.1:8899", want: "127.0.0.1"},
		{name: "ipv6 hostport", in: "[::1]:8899", want: "::1"},
		{name: "v4 mapped ipv6", in: "[::ffff:127.0.0.1]:8899", want: "127.0.0.1"},
		{name: "raw host", in: "localhost", want: "localhost"},
		{name: "empty", in: "", want: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseRemoteIP(tc.in)
			if got != tc.want {
				t.Fatalf("parseRemoteIP(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestNormalizeToolTarget(t *testing.T) {
	tests := []struct {
		name    string
		target  string
		want    string
		wantErr bool
	}{
		{name: "hostname", target: "example.com", want: "example.com"},
		{name: "hostname and port", target: "example.com:443", want: "example.com"},
		{name: "url with path", target: "https://example.com/status", want: "example.com"},
		{name: "ipv4 with trailing slash", target: "http://127.0.0.1/", want: "127.0.0.1"},
		{name: "ipv6", target: "2001:db8::1", want: "2001:db8::1"},
		{name: "bracketed ipv6 and port", target: "[2001:db8::1]:443", want: "2001:db8::1"},
		{name: "unsupported scheme", target: "ftp://example.com/file", wantErr: true},
		{name: "empty", target: "  ", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeToolTarget(tt.target)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("normalizeToolTarget(%q) should fail", tt.target)
				}
				return
			}
			if err != nil {
				t.Fatalf("normalizeToolTarget(%q) returned error: %v", tt.target, err)
			}
			if got != tt.want {
				t.Fatalf("normalizeToolTarget(%q) = %q, want %q", tt.target, got, tt.want)
			}
		})
	}
}

func TestResolveToolIPAddrSupportsBothFamilies(t *testing.T) {
	ipaddr, err := resolveToolIPAddr("127.0.0.1")
	if err != nil {
		t.Fatalf("resolveToolIPAddr returned error: %v", err)
	}
	if got := ipaddr.IP.String(); got != "127.0.0.1" {
		t.Fatalf("resolveToolIPAddr IP = %q, want 127.0.0.1", got)
	}

	if addr, err := resolveToolIPAddr("2001:db8::1"); err != nil || addr.String() != "2001:db8::1" {
		t.Fatalf("resolveToolIPAddr failed for IPv6 target: %v", err)
	}
}

func TestResolveToolIPAddrContextHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := resolveToolIPAddrContext(ctx, "127.0.0.1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("resolveToolIPAddrContext error = %v, want context canceled", err)
	}
}

func TestAuthUserIpSupportsIPv6(t *testing.T) {
	withAuthMaps(
		map[string]bool{"::1": true},
		nil,
		func() {
			if !AuthUserIp("[::1]:34567") {
				t.Fatalf("AuthUserIp should allow IPv6 loopback")
			}
			if AuthUserIp("127.0.0.1:34567") {
				t.Fatalf("AuthUserIp should reject address not in whitelist")
			}
		},
	)
}

func TestAuthAgentIpSupportsIPv6(t *testing.T) {
	withAuthMaps(
		map[string]bool{"10.0.0.1": true},
		map[string]bool{"::1": true},
		func() {
			if !AuthAgentIp("[::1]:40000", false) {
				t.Fatalf("AuthAgentIp should allow IPv6 agent address")
			}
			if AuthAgentIp("127.0.0.1:40000", false) {
				t.Fatalf("AuthAgentIp should reject address not in agent whitelist")
			}
		},
	)
}

func TestAuthAgentIpBypassConditions(t *testing.T) {
	withAuthMaps(
		map[string]bool{},
		map[string]bool{"1.1.1.1": true},
		func() {
			if !AuthAgentIp("not-a-hostport", true) {
				t.Fatalf("AuthAgentIp should allow when drt=true and user whitelist is empty")
			}
		},
	)

	withAuthMaps(
		map[string]bool{"10.0.0.1": true},
		map[string]bool{},
		func() {
			if !AuthAgentIp("not-a-hostport", false) {
				t.Fatalf("AuthAgentIp should allow when agent whitelist is empty")
			}
		},
	)
}

func TestRenderJsonSuccess(t *testing.T) {
	rec := httptest.NewRecorder()
	RenderJson(rec, map[string]string{"status": "ok"})

	if rec.Code != http.StatusOK {
		t.Fatalf("RenderJson status code = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("RenderJson content-type = %q, want contains application/json", ct)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"status":"ok"`) {
		t.Fatalf("RenderJson body = %q, want contains serialized json", body)
	}
}

func TestRenderJsonMarshalError(t *testing.T) {
	rec := httptest.NewRecorder()
	RenderJson(rec, map[string]any{"bad": make(chan int)})

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("RenderJson status code = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestRequireMethod(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/saveconfig.json", nil)
	if requireMethod(recorder, request, http.MethodPost) {
		t.Fatalf("requireMethod should reject unexpected method")
	}
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusMethodNotAllowed)
	}
	if allow := recorder.Header().Get("Allow"); allow != http.MethodPost {
		t.Fatalf("Allow header = %q, want POST", allow)
	}
}

func TestPasswordMatches(t *testing.T) {
	tests := []struct {
		name      string
		submitted string
		expected  string
		want      bool
	}{
		{name: "matching password", submitted: "smartping", expected: "smartping", want: true},
		{name: "different password", submitted: "smartpong", expected: "smartping"},
		{name: "different length", submitted: "smartping-extra", expected: "smartping"},
		{name: "matching unicode password", submitted: "监控密码", expected: "监控密码", want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := passwordMatches(tt.submitted, tt.expected); got != tt.want {
				t.Fatalf("passwordMatches() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPasswordAttemptTrackerRateLimitsAndResets(t *testing.T) {
	now := time.Date(2026, 9, 2, 10, 0, 0, 0, time.UTC)
	tracker := newPasswordAttemptTracker()

	for attempt := 1; attempt < passwordFailureLimit; attempt++ {
		matched, retryAfter := tracker.verify("192.0.2.10:1000", "wrong", "correct", true, now)
		if matched || retryAfter != 0 {
			t.Fatalf("attempt %d = matched %v, retry %v; want ordinary failure", attempt, matched, retryAfter)
		}
	}

	matched, retryAfter := tracker.verify("192.0.2.10:2000", "wrong", "correct", true, now)
	if matched || retryAfter != passwordFailureWindow {
		t.Fatalf("limit attempt = matched %v, retry %v; want retry %v", matched, retryAfter, passwordFailureWindow)
	}
	matched, retryAfter = tracker.verify("192.0.2.10:3000", "correct", "correct", true, now.Add(time.Minute))
	if matched || retryAfter != 4*time.Minute {
		t.Fatalf("locked correct attempt = matched %v, retry %v; want retry %v", matched, retryAfter, 4*time.Minute)
	}
	matched, retryAfter = tracker.verify("192.0.2.10:4000", "correct", "correct", true, now.Add(passwordFailureWindow))
	if !matched || retryAfter != 0 {
		t.Fatalf("attempt after window = matched %v, retry %v; want success", matched, retryAfter)
	}

	tracker.verify("192.0.2.10:5000", "wrong", "correct", true, now.Add(passwordFailureWindow))
	matched, retryAfter = tracker.verify("192.0.2.10:5000", "correct", "correct", true, now.Add(passwordFailureWindow))
	if !matched || retryAfter != 0 {
		t.Fatalf("correct password should clear failures: matched %v, retry %v", matched, retryAfter)
	}
	for attempt := 1; attempt < passwordFailureLimit; attempt++ {
		matched, retryAfter = tracker.verify("192.0.2.10:5000", "wrong", "correct", true, now.Add(passwordFailureWindow))
		if matched || retryAfter != 0 {
			t.Fatalf("post-reset attempt %d = matched %v, retry %v; want ordinary failure", attempt, matched, retryAfter)
		}
	}
}

func TestPasswordAttemptTrackerRejectsMissingEmptyPassword(t *testing.T) {
	tracker := newPasswordAttemptTracker()
	matched, retryAfter := tracker.verify("192.0.2.11:1000", "", "", false, time.Now())
	if matched || retryAfter != 0 {
		t.Fatalf("missing password = matched %v, retry %v; want ordinary failure", matched, retryAfter)
	}

	matched, retryAfter = tracker.verify("192.0.2.11:1000", "", "", true, time.Now())
	if !matched || retryAfter != 0 {
		t.Fatalf("submitted empty password = matched %v, retry %v; want success", matched, retryAfter)
	}
}

func TestPasswordAttemptTrackerBoundsClientState(t *testing.T) {
	tracker := newPasswordAttemptTracker()
	now := time.Date(2026, 9, 2, 10, 0, 0, 0, time.UTC)
	for client := 0; client <= maxPasswordClients; client++ {
		remoteAddr := fmt.Sprintf("client-%d", client)
		tracker.verify(remoteAddr, "wrong", "correct", true, now.Add(time.Duration(client)*time.Second))
	}
	if got := len(tracker.attempts); got != maxPasswordClients {
		t.Fatalf("tracked clients = %d, want %d", got, maxPasswordClients)
	}
	if _, exists := tracker.attempts["client-0"]; exists {
		t.Fatalf("oldest client was not evicted")
	}
}

func TestResponseHeaders(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	server := newHTTPServer(":8899", handler)

	tests := []struct {
		name             string
		path             string
		wantCacheControl string
		wantPragma       string
	}{
		{
			name:             "API responses are not cached",
			path:             "/api/config.json",
			wantCacheControl: apiCacheControl,
			wantPragma:       "no-cache",
		},
		{
			name: "static responses preserve route cache policy",
			path: "/assets/index-abc123.js",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, tt.path, nil)
			server.Handler.ServeHTTP(recorder, request)

			if got := recorder.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
			}
			if got := recorder.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
				t.Fatalf("X-Frame-Options = %q, want SAMEORIGIN", got)
			}
			if got := recorder.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'self'" {
				t.Fatalf("Content-Security-Policy = %q, want frame-ancestors 'self'", got)
			}
			if got := recorder.Header().Get("Permissions-Policy"); got != "camera=(), geolocation=(), microphone=()" {
				t.Fatalf("Permissions-Policy = %q", got)
			}
			if got := recorder.Header().Get("Referrer-Policy"); got != "no-referrer" {
				t.Fatalf("Referrer-Policy = %q, want no-referrer", got)
			}
			if got := recorder.Header().Get("Cache-Control"); got != tt.wantCacheControl {
				t.Fatalf("Cache-Control = %q, want %q", got, tt.wantCacheControl)
			}
			if got := recorder.Header().Get("Pragma"); got != tt.wantPragma {
				t.Fatalf("Pragma = %q, want %q", got, tt.wantPragma)
			}
		})
	}
}

func TestResponseHeadersRejectCrossOriginWrites(t *testing.T) {
	tests := []struct {
		name          string
		method        string
		path          string
		origin        string
		fetchSite     string
		wantStatus    int
		wantCallCount int
	}{
		{
			name:          "same-origin POST",
			method:        http.MethodPost,
			origin:        "https://monitor.example",
			wantStatus:    http.StatusNoContent,
			wantCallCount: 1,
		},
		{
			name:       "cross-origin POST",
			method:     http.MethodPost,
			origin:     "https://attacker.example",
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "cross-site fetch metadata",
			method:     http.MethodPost,
			fetchSite:  "cross-site",
			wantStatus: http.StatusForbidden,
		},
		{
			name:          "GET with only an Origin header remains readable by the handler",
			method:        http.MethodGet,
			origin:        "https://attacker.example",
			wantStatus:    http.StatusNoContent,
			wantCallCount: 1,
		},
		{
			name:       "cross-site API GET",
			method:     http.MethodGet,
			fetchSite:  "cross-site",
			wantStatus: http.StatusForbidden,
		},
		{
			name:          "cross-site static GET",
			method:        http.MethodGet,
			path:          "/assets/index.js",
			fetchSite:     "cross-site",
			wantStatus:    http.StatusNoContent,
			wantCallCount: 1,
		},
		{
			name:          "CLI POST without browser headers",
			method:        http.MethodPost,
			wantStatus:    http.StatusNoContent,
			wantCallCount: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			callCount := 0
			handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				callCount++
				w.WriteHeader(http.StatusNoContent)
			})
			server := newHTTPServer(":8899", handler)
			recorder := httptest.NewRecorder()
			path := tt.path
			if path == "" {
				path = "/api/saveconfig.json"
			}
			request := httptest.NewRequest(tt.method, path, nil)
			request.Host = "monitor.example"
			if tt.origin != "" {
				request.Header.Set("Origin", tt.origin)
			}
			if tt.fetchSite != "" {
				request.Header.Set("Sec-Fetch-Site", tt.fetchSite)
			}
			server.Handler.ServeHTTP(recorder, request)

			if recorder.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", recorder.Code, tt.wantStatus)
			}
			if callCount != tt.wantCallCount {
				t.Fatalf("handler call count = %d, want %d", callCount, tt.wantCallCount)
			}
		})
	}
}

func TestAppHandlerServesSanitizedConfig(t *testing.T) {
	oldConfig := g.ConfigSnapshot()
	g.SetConfig(g.Config{
		Name:       "local-node",
		Addr:       "127.0.0.1",
		Password:   "must-not-leak",
		Authiplist: "",
		Network: map[string]g.NetworkMember{
			"127.0.0.1": {Name: "local-node", Addr: "127.0.0.1"},
		},
	})
	defer g.SetConfig(oldConfig)

	server := newHTTPServer(":8899", newAppHandler())
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/config.json", nil)
	server.Handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("config endpoint status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if got := recorder.Header().Get("Cache-Control"); got != apiCacheControl {
		t.Fatalf("Cache-Control = %q, want %q", got, apiCacheControl)
	}
	var config g.Config
	if err := json.Unmarshal(recorder.Body.Bytes(), &config); err != nil {
		t.Fatalf("decode config response: %v", err)
	}
	if config.Name != "local-node" {
		t.Fatalf("config name = %q, want local-node", config.Name)
	}
	if config.Password != "" {
		t.Fatalf("config endpoint leaked password %q", config.Password)
	}
}

func TestAppHandlerRejectsWrongConfigMethod(t *testing.T) {
	server := newHTTPServer(":8899", newAppHandler())
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/config.json", nil)
	server.Handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("config endpoint status = %d, want %d", recorder.Code, http.StatusMethodNotAllowed)
	}
	if got := recorder.Header().Get("Allow"); got != http.MethodGet {
		t.Fatalf("Allow = %q, want GET", got)
	}
}

func TestAppHandlerRejectsInvalidMappingTime(t *testing.T) {
	server := newHTTPServer(":8899", newAppHandler())
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/mapping.json?d=not-a-time", nil)
	server.Handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotAcceptable {
		t.Fatalf("mapping endpoint status = %d, want %d", recorder.Code, http.StatusNotAcceptable)
	}
	if !strings.Contains(recorder.Body.String(), "Invalid Mapping Time") {
		t.Fatalf("mapping endpoint body = %q, want validation error", recorder.Body.String())
	}
}

func TestPingEndpointDistinguishesMissingSamplesAndPreservesQueryTimezone(t *testing.T) {
	oldConfig, oldDatabase, oldTimezone, oldLocal := g.ConfigSnapshot(), g.Db, g.LocalTimezone, time.Local
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		database.Close()
		g.Db, g.LocalTimezone, time.Local = oldDatabase, oldTimezone, oldLocal
		g.SetConfig(oldConfig)
	}()
	_, err = database.Exec(`CREATE TABLE pinglog (logtime TEXT, target TEXT, maxdelay TEXT, mindelay TEXT, avgdelay TEXT, losspk TEXT);
		INSERT INTO pinglog VALUES ('2026-01-01 10:00', '192.0.2.1', '0', '0', '0', '0');
		INSERT INTO pinglog VALUES ('2026-01-01 10:02', '192.0.2.1', '0', '0', '0', '100');`)
	if err != nil {
		t.Fatal(err)
	}
	g.Db = database
	time.Local = time.UTC
	g.SetConfig(g.Config{Addr: "127.0.0.1", Network: map[string]g.NetworkMember{}})
	for _, location := range []*time.Location{time.UTC, time.FixedZone("UTC+8", 8*60*60)} {
		t.Run(location.String(), func(t *testing.T) {
			g.LocalTimezone = location
			query := url.Values{"ip": {"192.0.2.1"}, "starttime": {"2026-01-01 10:00"}, "endtime": {"2026-01-01 10:02"}}
			recorder := httptest.NewRecorder()
			newAppHandler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/ping.json?"+query.Encode(), nil))
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d: %s", recorder.Code, recorder.Body.String())
			}
			var result map[string][]string
			if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			for key, expected := range map[string]string{
				"lastcheck": "2026-01-01 10:00,2026-01-01 10:01,2026-01-01 10:02",
				"maxdelay":  "0,-,0", "mindelay": "0,-,0", "avgdelay": "0,-,0", "losspk": "0,-,100",
			} {
				if got := strings.Join(result[key], ","); got != expected {
					t.Errorf("%s = %q, want %q", key, got, expected)
				}
			}
		})
	}
}

func TestPingEndpointRejectsAmbiguousOrEmptyTargetsBeforeDatabaseAccess(t *testing.T) {
	oldConfig, oldDatabase := g.ConfigSnapshot(), g.Db
	defer func() {
		g.Db = oldDatabase
		g.SetConfig(oldConfig)
	}()
	g.Db = nil
	g.SetConfig(g.Config{Addr: "127.0.0.1", Network: map[string]g.NetworkMember{}})
	handler := newAppHandler()
	for _, query := range []string{
		"", "ip=", "ip=+%09", "ip=192.0.2.1&ip=192.0.2.2", "ip=192.0.2.1&ip=192.0.2.1",
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/ping.json?"+query, nil))
		if response.Code != http.StatusNotAcceptable {
			t.Fatalf("query %q returned %d: %s", query, response.Code, response.Body.String())
		}
	}
}

func BenchmarkEmptyPingHistory(b *testing.B) {
	oldConfig, oldDatabase, oldTimezone := g.ConfigSnapshot(), g.Db, g.LocalTimezone
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		b.Fatal(err)
	}
	defer func() {
		database.Close()
		g.Db, g.LocalTimezone = oldDatabase, oldTimezone
		g.SetConfig(oldConfig)
	}()
	if _, err := database.Exec(`CREATE TABLE pinglog (logtime TEXT, target TEXT, maxdelay TEXT, mindelay TEXT, avgdelay TEXT, losspk TEXT)`); err != nil {
		b.Fatal(err)
	}
	g.Db, g.LocalTimezone = database, time.UTC
	g.SetConfig(g.Config{Addr: "127.0.0.1", Network: map[string]g.NetworkMember{}})
	handler := newAppHandler()
	query := url.Values{"ip": {"192.0.2.1"}, "starttime": {"2026-01-01 00:00"}, "endtime": {"2026-02-01 00:00"}}
	path := "/api/ping.json?" + query.Encode()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK {
			b.Fatalf("status %d: %s", response.Code, response.Body.String())
		}
	}
}

func TestAlertsEndpointIncludesWholeSelectedDay(t *testing.T) {
	oldConfig := g.ConfigSnapshot()
	oldDatabase := g.Db
	oldTimezone := g.LocalTimezone
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open alert database: %v", err)
	}
	defer func() {
		_ = database.Close()
		g.Db = oldDatabase
		g.LocalTimezone = oldTimezone
		g.SetConfig(oldConfig)
	}()

	if _, err := database.Exec(`CREATE TABLE alertlog (
		logtime TEXT,
		targetip TEXT,
		targetname TEXT,
		tracert TEXT
	)`); err != nil {
		t.Fatalf("create alert table: %v", err)
	}
	for _, row := range []struct {
		logtime string
		target  string
	}{
		{logtime: "2026-09-01 23:59", target: "192.0.2.1"},
		{logtime: "2026-09-02 00:00", target: "192.0.2.2"},
		{logtime: "2026-09-02 23:59", target: "192.0.2.3"},
		{logtime: "2026-09-03 00:00", target: "192.0.2.4"},
	} {
		if _, err := database.Exec(
			"INSERT INTO alertlog(logtime, targetip, targetname, tracert) VALUES (?, ?, ?, ?)",
			row.logtime,
			row.target,
			row.target,
			"trace",
		); err != nil {
			t.Fatalf("insert alert at %s: %v", row.logtime, err)
		}
	}

	g.Db = database
	g.LocalTimezone = time.UTC
	g.SetConfig(g.Config{
		Name:       "local-node",
		Addr:       "127.0.0.1",
		Authiplist: "",
		Network: map[string]g.NetworkMember{
			"127.0.0.1": {Name: "local-node", Addr: "127.0.0.1"},
		},
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/alert.json?date=2026-09-02", nil)
	newHTTPServer(":8899", newAppHandler()).Handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("alerts endpoint status = %d, want %d: %s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response []json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode alerts response: %v", err)
	}
	if len(response) != 2 {
		t.Fatalf("alerts response sections = %d, want 2", len(response))
	}
	var dates []string
	if err := json.Unmarshal(response[0], &dates); err != nil {
		t.Fatalf("decode alert dates: %v", err)
	}
	if got := strings.Join(dates, ","); got != "2026-09-03,2026-09-02,2026-09-01" {
		t.Fatalf("alert dates = %s, want unique dates newest first", got)
	}
	var alerts []g.AlertLog
	if err := json.Unmarshal(response[1], &alerts); err != nil {
		t.Fatalf("decode alert rows: %v", err)
	}
	if len(alerts) != 2 {
		t.Fatalf("selected-day alerts = %#v, want two rows", alerts)
	}
	alertTimes := make(map[string]bool, len(alerts))
	for _, alert := range alerts {
		alertTimes[alert.Logtime] = true
	}
	for _, expected := range []string{"2026-09-02 00:00", "2026-09-02 23:59"} {
		if !alertTimes[expected] {
			t.Fatalf("selected-day alert times = %#v, missing %s", alertTimes, expected)
		}
	}
	t.Run("legacy date prefix", func(t *testing.T) {
		legacy := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/api/alert.json?date=alertlog-2026-09-02", nil)
		newAppHandler().ServeHTTP(legacy, request)
		if legacy.Code != http.StatusOK || legacy.Body.String() != recorder.Body.String() {
			t.Fatalf("legacy date response differs: status %d, body %s", legacy.Code, legacy.Body.String())
		}
	})
	t.Run("database scan errors release rows and permit recovery", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			logtime any
			target  any
			message string
		}{
			{name: "invalid date", logtime: "invalid timestamp", target: "bad-date", message: "Read alert dates failed"},
			{name: "null record field", logtime: "2026-09-02 12:00", target: nil, message: "Read alert data failed"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				result, err := database.Exec("INSERT INTO alertlog(logtime, targetip, targetname, tracert) VALUES (?, ?, 'broken', 'trace')", tc.logtime, tc.target)
				if err != nil {
					t.Fatal(err)
				}
				id, err := result.LastInsertId()
				if err != nil {
					t.Fatal(err)
				}
				failed := httptest.NewRecorder()
				newAppHandler().ServeHTTP(failed, httptest.NewRequest(http.MethodGet, "/api/alert.json?date=2026-09-02", nil))
				if failed.Code != http.StatusInternalServerError || strings.TrimSpace(failed.Body.String()) != tc.message {
					t.Fatalf("scan error response = %d %q", failed.Code, failed.Body.String())
				}
				if stats := database.Stats(); stats.InUse != 0 {
					t.Fatalf("query connection remains in use after scan failure: %+v", stats)
				}
				if _, err := database.Exec("DELETE FROM alertlog WHERE rowid = ?", id); err != nil {
					t.Fatal(err)
				}
				recovered := httptest.NewRecorder()
				newAppHandler().ServeHTTP(recovered, httptest.NewRequest(http.MethodGet, "/api/alert.json?date=2026-09-02", nil))
				if recovered.Code != http.StatusOK || recovered.Body.String() != recorder.Body.String() {
					t.Fatalf("recovery response = %d %q", recovered.Code, recovered.Body.String())
				}
			})
		}
	})
	t.Run("reject malformed dates before querying the database", func(t *testing.T) {
		g.Db = nil
		defer func() { g.Db = database }()
		for _, query := range []string{
			"date=2026-09-02&date=2026-09-03",
			"date=2026-09-02&date=2026-09-02",
			"date=2026-alertlog-09-02",
			"date=alertlog-alertlog-2026-09-02",
			"date=2026-09-02alertlog-",
			"date=2026-02-30",
			"date=",
		} {
			invalid := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/api/alert.json?"+query, nil)
			newAppHandler().ServeHTTP(invalid, request)
			if invalid.Code != http.StatusNotAcceptable {
				t.Fatalf("query %q status = %d, want %d", query, invalid.Code, http.StatusNotAcceptable)
			}
		}
	})
}

func TestAppHandlerSavesConfigAndProtectsServerFields(t *testing.T) {
	oldConfig := g.ConfigSnapshot()
	oldRoot := g.Root
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "conf"), 0755); err != nil {
		t.Fatalf("create config directory: %v", err)
	}
	current := validTestConfig()
	current.Ver = "v1.7.24"
	current.Password = "current-password"
	g.Root = root
	g.SetConfig(current)
	defer func() {
		g.Root = oldRoot
		g.SetConfig(oldConfig)
	}()

	candidate := validTestConfig()
	candidate.Name = "updated-node"
	candidate.Port = 9999
	candidate.Ver = "client-version"
	candidate.Password = "client-password"
	candidateJSON, err := json.Marshal(candidate)
	if err != nil {
		t.Fatalf("encode candidate config: %v", err)
	}
	handler := newHTTPServer(":8899", newAppHandler()).Handler
	configPath := filepath.Join(root, "conf", "config.json")

	t.Run("wrong password does not write config", func(t *testing.T) {
		form := url.Values{
			"password": {"wrong-password"},
			"config":   {string(candidateJSON)},
		}
		request := httptest.NewRequest(http.MethodPost, "/api/saveconfig.json", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("save status = %d, want %d", recorder.Code, http.StatusOK)
		}
		var result map[string]string
		if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
			t.Fatalf("decode save response: %v", err)
		}
		if result["status"] != "false" {
			t.Fatalf("save status payload = %q, want false", result["status"])
		}
		if _, err := os.Stat(configPath); !os.IsNotExist(err) {
			t.Fatalf("wrong password created config file: %v", err)
		}
	})

	t.Run("valid password saves sanitized config", func(t *testing.T) {
		form := url.Values{
			"password": {current.Password},
			"config":   {string(candidateJSON)},
		}
		request := httptest.NewRequest(http.MethodPost, "/api/saveconfig.json", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("save status = %d, want %d", recorder.Code, http.StatusOK)
		}
		var result map[string]string
		if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
			t.Fatalf("decode save response: %v", err)
		}
		if result["status"] != "true" {
			t.Fatalf("save status payload = %q, want true: %s", result["status"], recorder.Body.String())
		}

		saved := g.ConfigSnapshot()
		if saved.Name != candidate.Name {
			t.Fatalf("saved name = %q, want %q", saved.Name, candidate.Name)
		}
		if saved.Port != current.Port || saved.Ver != current.Ver || saved.Password != current.Password {
			t.Fatalf("protected fields changed: port=%d version=%q password=%q", saved.Port, saved.Ver, saved.Password)
		}
		data, err := os.ReadFile(configPath)
		if err != nil {
			t.Fatalf("read saved config: %v", err)
		}
		var diskConfig g.Config
		if err := json.Unmarshal(data, &diskConfig); err != nil {
			t.Fatalf("decode saved config: %v", err)
		}
		if diskConfig.Name != candidate.Name || diskConfig.Port != current.Port || diskConfig.Password != current.Password {
			t.Fatalf("disk config does not match applied config: %#v", diskConfig)
		}
	})
}

func TestConfigPasswordRateLimitIsSharedAcrossEndpoints(t *testing.T) {
	oldConfig := g.ConfigSnapshot()
	oldAttempts := configPasswordAttempts
	configPasswordAttempts = newPasswordAttemptTracker()
	g.SetConfig(g.Config{Password: "correct-password"})
	defer func() {
		configPasswordAttempts = oldAttempts
		g.SetConfig(oldConfig)
	}()

	handler := newHTTPServer(":8899", newAppHandler()).Handler
	remoteAddr := "192.0.2.25:1234"
	for attempt := 1; attempt <= passwordFailureLimit; attempt++ {
		form := url.Values{"password": {"wrong-password"}}
		request := httptest.NewRequest(http.MethodPost, "/api/verify-password.json", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.RemoteAddr = remoteAddr
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)

		wantStatus := http.StatusOK
		if attempt == passwordFailureLimit {
			wantStatus = http.StatusTooManyRequests
		}
		if recorder.Code != wantStatus {
			t.Fatalf("attempt %d status = %d, want %d: %s", attempt, recorder.Code, wantStatus, recorder.Body.String())
		}
		if attempt == passwordFailureLimit && recorder.Header().Get("Retry-After") == "" {
			t.Fatalf("rate-limited response is missing Retry-After")
		}
		if got := recorder.Result().Header.Get("Content-Length"); got != fmt.Sprint(recorder.Body.Len()) {
			t.Fatalf("attempt %d committed Content-Length = %q, want %d", attempt, got, recorder.Body.Len())
		}
	}

	form := url.Values{"password": {"correct-password"}}
	request := httptest.NewRequest(http.MethodPost, "/api/saveconfig.json", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.RemoteAddr = remoteAddr
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("shared save limit status = %d, want %d: %s", recorder.Code, http.StatusTooManyRequests, recorder.Body.String())
	}
	var result map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode rate-limit response: %v", err)
	}
	if result["error"] != "password_rate_limited" {
		t.Fatalf("rate-limit error = %v, want password_rate_limited", result["error"])
	}
}

func TestSetStaticCacheHeaders(t *testing.T) {
	tests := []struct {
		name        string
		path        string
		spaFallback bool
		want        string
	}{
		{name: "hashed asset", path: "/assets/index-AbCd1234.js", want: immutableAssetCacheControl},
		{name: "regular static file", path: "/favicon.ico", want: staticFileCacheControl},
		{name: "index file", path: "/index.html", want: indexCacheControl},
		{name: "root", path: "/", want: indexCacheControl},
		{name: "SPA route", path: "/topology", spaFallback: true, want: indexCacheControl},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			setStaticCacheHeaders(recorder, tt.path, tt.spaFallback)
			if got := recorder.Header().Get("Cache-Control"); got != tt.want {
				t.Fatalf("Cache-Control = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestIndexRoutesDistinguishAPISPARoutesAndStaticFiles(t *testing.T) {
	withAuthMaps(nil, nil, func() {
		mux := http.NewServeMux()
		configIndexRoutes(mux)
		tests := []struct {
			name             string
			requestPath      string
			wantStatus       int
			wantIndex        bool
			wantCacheControl string
		}{
			{name: "API root", requestPath: "/api", wantStatus: http.StatusNotFound},
			{name: "SPA route", requestPath: "/topology", wantStatus: http.StatusOK, wantIndex: true, wantCacheControl: indexCacheControl},
			{name: "SPA route below dotted directory", requestPath: "/site.v2/topology", wantStatus: http.StatusOK, wantIndex: true, wantCacheControl: indexCacheControl},
			{name: "missing static asset", requestPath: "/assets/missing.js", wantStatus: http.StatusNotFound, wantCacheControl: "no-store"},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				recorder := httptest.NewRecorder()
				request := httptest.NewRequest(http.MethodGet, tt.requestPath, nil)
				mux.ServeHTTP(recorder, request)

				if recorder.Code != tt.wantStatus {
					t.Fatalf("status = %d, want %d: %s", recorder.Code, tt.wantStatus, recorder.Body.String())
				}
				if got := strings.Contains(recorder.Body.String(), `<div id="app"></div>`); got != tt.wantIndex {
					t.Fatalf("index marker present = %v, want %v", got, tt.wantIndex)
				}
				if tt.wantCacheControl != "" {
					if got := recorder.Header().Get("Cache-Control"); got != tt.wantCacheControl {
						t.Fatalf("Cache-Control = %q, want %q", got, tt.wantCacheControl)
					}
				}
			})
		}
	})
}

func TestParseFormLimited(t *testing.T) {
	t.Run("accepts form within limit", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("password=ok"))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if !parseFormLimited(recorder, request, 64) {
			t.Fatalf("parseFormLimited should accept small form: %s", recorder.Body.String())
		}
		if got := request.Form.Get("password"); got != "ok" {
			t.Fatalf("password = %q, want ok", got)
		}
	})

	t.Run("rejects oversized form", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("password=too-long"))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if parseFormLimited(recorder, request, 8) {
			t.Fatalf("parseFormLimited should reject oversized form")
		}
		if recorder.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want %d", recorder.Code, http.StatusRequestEntityTooLarge)
		}
	})
}

func TestResolvePingTimeRange(t *testing.T) {
	now := time.Date(2026, 7, 17, 12, 34, 45, 0, time.UTC)

	t.Run("default six hours", func(t *testing.T) {
		start, end, err := resolvePingTimeRange(url.Values{}, now, time.UTC)
		if err != nil {
			t.Fatalf("resolvePingTimeRange returned error: %v", err)
		}
		if got := end.Sub(start); got != 6*time.Hour {
			t.Fatalf("default range = %v, want %v", got, 6*time.Hour)
		}
		if end.Second() != 0 {
			t.Fatalf("default end should be minute-aligned: %v", end)
		}
	})

	t.Run("valid custom range", func(t *testing.T) {
		values := url.Values{
			"starttime": {"2026-07-10 12:00"},
			"endtime":   {"2026-07-17 12:00"},
		}
		if _, _, err := resolvePingTimeRange(values, now, time.UTC); err != nil {
			t.Fatalf("valid range returned error: %v", err)
		}
	})

	cases := map[string]url.Values{
		"duplicate start": {
			"starttime": {"2026-07-10 12:00", "2026-07-11 12:00"},
			"endtime":   {"2026-07-17 12:00"},
		},
		"duplicate end": {
			"starttime": {"2026-07-10 12:00"},
			"endtime":   {"2026-07-17 12:00", "2026-07-18 12:00"},
		},
		"identical repeated values": {
			"starttime": {"2026-07-10 12:00", "2026-07-10 12:00"},
			"endtime":   {"2026-07-17 12:00", "2026-07-17 12:00"},
		},
		"empty start values": {
			"starttime": {},
			"endtime":   {"2026-07-17 12:00"},
		},
		"empty end value": {
			"starttime": {"2026-07-10 12:00"},
			"endtime":   {""},
		},
		"missing end": {
			"starttime": {"2026-07-10 12:00"},
		},
		"invalid date": {
			"starttime": {"invalid"},
			"endtime":   {"2026-07-17 12:00"},
		},
		"reversed": {
			"starttime": {"2026-07-17 12:00"},
			"endtime":   {"2026-07-10 12:00"},
		},
		"over limit": {
			"starttime": {"2026-06-01 12:00"},
			"endtime":   {"2026-07-17 12:00"},
		},
	}
	for name, values := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, err := resolvePingTimeRange(values, now, time.UTC); err == nil {
				t.Fatalf("resolvePingTimeRange should reject %s", name)
			}
		})
	}
}

func TestResolvePingTimeRangeBoundaries(t *testing.T) {
	location := time.FixedZone("UTC+8", 8*60*60)
	now := time.Date(2026, 7, 17, 12, 0, 0, 0, location)
	for _, minutes := range []int{0, maxPingRangeMinutes, maxPingRangeMinutes + 1} {
		startValue := now.Add(-time.Duration(minutes) * time.Minute)
		values := url.Values{
			"starttime": {startValue.Format("2006-01-02 15:04")},
			"endtime":   {now.Format("2006-01-02 15:04")},
		}
		start, end, err := resolvePingTimeRange(values, now, location)
		if minutes > maxPingRangeMinutes {
			if err == nil {
				t.Fatal("range one minute above the limit was accepted")
			}
			continue
		}
		if err != nil || !start.Equal(startValue) || !end.Equal(now) {
			t.Fatalf("range %d minutes: got %v to %v, error %v", minutes, start, end, err)
		}
	}
}

func TestResolveMappingDataKey(t *testing.T) {
	location := time.FixedZone("UTC+8", 8*60*60)
	now := time.Date(2026, 9, 2, 4, 30, 45, 0, time.UTC)

	key, err := resolveMappingDataKey(url.Values{}, now, location)
	if err != nil || key != "2026-09-02 12:30" {
		t.Fatalf("default key = %q, err %v; want 2026-09-02 12:30", key, err)
	}

	key, err = resolveMappingDataKey(url.Values{"d": {"2026-09-01 08:05"}}, now, location)
	if err != nil || key != "2026-09-01 08:05" {
		t.Fatalf("explicit key = %q, err %v; want preserved value", key, err)
	}

	invalidValues := []url.Values{
		{"d": {""}},
		{"d": {"2026-09-01"}},
		{"d": {"2026-09-01 08:05", "2026-09-01 08:06"}},
	}
	for _, values := range invalidValues {
		if _, err := resolveMappingDataKey(values, now, location); err == nil {
			t.Fatalf("resolveMappingDataKey should reject %#v", values)
		}
	}
}

func TestMappingEndpointNormalizesAcceptedTimeFormats(t *testing.T) {
	oldConfig, oldDatabase, oldTimezone := g.ConfigSnapshot(), g.Db, g.LocalTimezone
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		database.Close()
		g.Db, g.LocalTimezone = oldDatabase, oldTimezone
		g.SetConfig(oldConfig)
	}()
	if _, err := database.Exec(`CREATE TABLE mappinglog (logtime TEXT, mapjson TEXT);
		INSERT INTO mappinglog VALUES ('2026-09-01 08:05', '{"ctcc":[{"name":"Shanghai","value":12}],"cucc":[],"cmcc":[]}');`); err != nil {
		t.Fatal(err)
	}
	g.Db = database
	g.LocalTimezone = time.FixedZone("UTC+8", 8*60*60)
	g.SetConfig(g.Config{Name: "local", Addr: "127.0.0.1", Network: map[string]g.NetworkMember{}})
	var baseline string
	for _, input := range []string{"2026-09-01 08:05", "2026-09-01 8:05", "2026-09-01  08:05"} {
		response := httptest.NewRecorder()
		query := url.Values{"d": {input}}
		newAppHandler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/mapping.json?"+query.Encode(), nil))
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Shanghai") {
			t.Fatalf("time %q returned %d %s; want stored sample", input, response.Code, response.Body.String())
		}
		if baseline == "" {
			baseline = response.Body.String()
		} else if response.Body.String() != baseline {
			t.Fatalf("equivalent time %q returned different data: %s", input, response.Body.String())
		}
	}
}

func TestCompletedPingTimelineSize(t *testing.T) {
	location := time.FixedZone("UTC+8", 8*60*60)
	now := time.Date(2026, 8, 13, 6, 25, 30, 0, time.UTC)

	tests := []struct {
		name       string
		lastcheck  []string
		populated  []bool
		wantLength int
	}{
		{
			name:       "removes missing current minute in server timezone",
			lastcheck:  []string{"2026-08-13 14:24", "2026-08-13 14:25"},
			populated:  []bool{true, false},
			wantLength: 1,
		},
		{
			name:       "keeps populated current minute even when values may be zero",
			lastcheck:  []string{"2026-08-13 14:25"},
			populated:  []bool{true},
			wantLength: 1,
		},
		{
			name:       "keeps a missing historical minute",
			lastcheck:  []string{"2026-08-13 14:23", "2026-08-13 14:24"},
			populated:  []bool{true, false},
			wantLength: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := completedPingTimelineSize(tt.lastcheck, tt.populated, now, location); got != tt.wantLength {
				t.Fatalf("completedPingTimelineSize() = %d, want %d", got, tt.wantLength)
			}
		})
	}
}

func TestDecodeMappingDataNormalizesResponseShape(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want map[string]int
	}{
		{
			name: "complete data",
			raw:  `{"ctcc":[{"value":12.5,"name":"北京"}],"cucc":[],"cmcc":[]}`,
			want: map[string]int{"ctcc": 1, "cucc": 0, "cmcc": 0},
		},
		{
			name: "null document",
			raw:  `null`,
			want: map[string]int{"ctcc": 0, "cucc": 0, "cmcc": 0},
		},
		{
			name: "missing and null carriers",
			raw:  `{"ctcc":null,"unknown":[{"value":1,"name":"ignored"}]}`,
			want: map[string]int{"ctcc": 0, "cucc": 0, "cmcc": 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := decodeMappingData(tt.raw)
			if err != nil {
				t.Fatalf("decodeMappingData returned error: %v", err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("carrier count = %d, want %d: %#v", len(got), len(tt.want), got)
			}
			for carrier, wantLength := range tt.want {
				values, ok := got[carrier]
				if !ok || values == nil || len(values) != wantLength {
					t.Fatalf("carrier %s = %#v, want non-nil length %d", carrier, values, wantLength)
				}
			}
		})
	}

	if _, err := decodeMappingData(`[]`); err == nil {
		t.Fatal("decodeMappingData should reject non-object data")
	}
}

func TestDecodeMappingDataRejectsIncompleteSamples(t *testing.T) {
	for _, raw := range []string{
		`{"ctcc":[null]}`,
		`{"ctcc":[{}]}`,
		`{"ctcc":[{"name":"Shanghai"}]}`,
		`{"ctcc":[{"name":"Shanghai","value":null}]}`,
		`{"cucc":[{"value":12}]}`,
		`{"cmcc":[{"name":null,"value":12}]}`,
		`{"ctcc":[{"name":"Shanghai","value":-1}]}`,
		`{"cucc":[{"name":"Shanghai","value":-0.001}]}`,
		`{"cmcc":[{"name":"Shanghai","value":-1e100}]}`,
	} {
		if data, err := decodeMappingData(raw); err == nil {
			t.Errorf("accepted incomplete sample %s as %#v", raw, data)
		}
	}
	data, err := decodeMappingData(`{"ctcc":[{"name":"Shanghai","value":0}],"cmcc":[{"name":"Beijing","value":2000}]}`)
	if err != nil || len(data["ctcc"]) != 1 || data["ctcc"][0].Value != 0 || len(data["cmcc"]) != 1 || data["cmcc"][0].Value != 2000 {
		t.Fatalf("valid zero or unreachable sample rejected: %#v, %v", data, err)
	}
}

func TestAllowToolRequestUsesClientIPAndCleansExpiredEntries(t *testing.T) {
	g.ToolLimitLock.Lock()
	oldToolLimit := g.ToolLimit
	g.ToolLimit = map[string]int{"expired": 800}
	g.ToolLimitLock.Unlock()
	defer func() {
		g.ToolLimitLock.Lock()
		g.ToolLimit = oldToolLimit
		g.ToolLimitLock.Unlock()
	}()

	if !allowToolRequest("192.0.2.1:10001", 1000, 30) {
		t.Fatalf("first request should be allowed")
	}
	if allowToolRequest("192.0.2.1:10002", 1001, 30) {
		t.Fatalf("same client IP should be rate-limited across source ports")
	}
	g.ToolLimitLock.RLock()
	_, expiredExists := g.ToolLimit["expired"]
	_, ipExists := g.ToolLimit["192.0.2.1"]
	g.ToolLimitLock.RUnlock()
	if expiredExists {
		t.Fatalf("expired rate-limit entry should be removed")
	}
	if !ipExists {
		t.Fatalf("rate-limit map should use normalized client IP")
	}
}

func TestAllowToolRequestAllowsZeroLimitAndExactBoundary(t *testing.T) {
	g.ToolLimitLock.Lock()
	oldToolLimit := g.ToolLimit
	g.ToolLimit = map[string]int{}
	g.ToolLimitLock.Unlock()
	defer func() {
		g.ToolLimitLock.Lock()
		g.ToolLimit = oldToolLimit
		g.ToolLimitLock.Unlock()
	}()

	if !allowToolRequest("192.0.2.1:10001", 1000, 0) || !allowToolRequest("192.0.2.1:10002", 1000, 0) {
		t.Fatalf("zero limit should disable rate limiting")
	}
	if len(g.ToolLimit) != 0 {
		t.Fatalf("disabled rate limiting should not retain client entries: %#v", g.ToolLimit)
	}

	if !allowToolRequest("192.0.2.1:10001", 1000, 30) {
		t.Fatalf("first request should be allowed")
	}
	if allowToolRequest("192.0.2.1:10002", 1029, 30) {
		t.Fatalf("request before the boundary should be rate-limited")
	}
	if !allowToolRequest("192.0.2.1:10003", 1030, 30) {
		t.Fatalf("request at the exact boundary should be allowed")
	}
}

func TestAllowToolRequestResetsClientAfterClockRollback(t *testing.T) {
	g.ToolLimitLock.Lock()
	oldToolLimit := g.ToolLimit
	g.ToolLimit = map[string]int{"192.0.2.1": 1000}
	g.ToolLimitLock.Unlock()
	defer func() {
		g.ToolLimitLock.Lock()
		g.ToolLimit = oldToolLimit
		g.ToolLimitLock.Unlock()
	}()

	if !allowToolRequest("192.0.2.1:10001", 900, 30) {
		t.Fatal("request after clock rollback should start a new rate-limit window")
	}
	g.ToolLimitLock.RLock()
	lastSeen := g.ToolLimit["192.0.2.1"]
	g.ToolLimitLock.RUnlock()
	if lastSeen != 900 {
		t.Fatalf("last seen = %d, want 900", lastSeen)
	}
}

func TestAllowToolRequestBoundsClientEntries(t *testing.T) {
	g.ToolLimitLock.Lock()
	oldToolLimit := g.ToolLimit
	g.ToolLimit = make(map[string]int, maxToolClients)
	for i := 0; i < maxToolClients; i++ {
		g.ToolLimit[fmt.Sprintf("client-%04d", i)] = i + 1
	}
	g.ToolLimitLock.Unlock()
	defer func() {
		g.ToolLimitLock.Lock()
		g.ToolLimit = oldToolLimit
		g.ToolLimitLock.Unlock()
	}()

	now := maxToolClients + 1
	if !allowToolRequest("192.0.2.1:10001", now, maxToolClients+10) {
		t.Fatal("new client should be allowed when the rate-limit table is full")
	}
	g.ToolLimitLock.RLock()
	entryCount := len(g.ToolLimit)
	_, oldestExists := g.ToolLimit["client-0000"]
	_, newClientExists := g.ToolLimit["192.0.2.1"]
	g.ToolLimitLock.RUnlock()
	if entryCount != maxToolClients {
		t.Fatalf("rate-limit entry count = %d, want %d", entryCount, maxToolClients)
	}
	if oldestExists || !newClientExists {
		t.Fatalf("rate-limit table did not evict the oldest client")
	}
}

func TestToolRequestConcurrencyLimitReleasesSlots(t *testing.T) {
	oldSlots := toolRequestSlots
	toolRequestSlots = make(chan struct{}, maxConcurrentTools)
	defer func() { toolRequestSlots = oldSlots }()

	for i := 0; i < maxConcurrentTools; i++ {
		if !acquireToolRequest() {
			t.Fatalf("acquireToolRequest rejected slot %d", i)
		}
	}
	if acquireToolRequest() {
		t.Fatal("acquireToolRequest should reject a request when all slots are occupied")
	}

	releaseToolRequest()
	if !acquireToolRequest() {
		t.Fatal("released tool request slot was not reusable")
	}
	for i := 0; i < maxConcurrentTools; i++ {
		releaseToolRequest()
	}
}

func TestToolsEndpointReturnsTooManyRequestsWhenConcurrencyIsFull(t *testing.T) {
	oldConfig := g.ConfigSnapshot()
	oldSlots := toolRequestSlots
	toolRequestSlots = make(chan struct{}, maxConcurrentTools)
	g.SetConfig(g.Config{Authiplist: ""})
	defer func() {
		toolRequestSlots = oldSlots
		g.SetConfig(oldConfig)
	}()

	for i := 0; i < maxConcurrentTools; i++ {
		if !acquireToolRequest() {
			t.Fatalf("fill tool request slot %d", i)
		}
	}
	defer func() {
		for i := 0; i < maxConcurrentTools; i++ {
			releaseToolRequest()
		}
	}()

	handler := newHTTPServer(":8899", newAppHandler()).Handler
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/tools.json?t=127.0.0.1", nil)
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("tools endpoint status = %d, want %d", recorder.Code, http.StatusTooManyRequests)
	}
	if recorder.Header().Get("Retry-After") != "1" {
		t.Fatalf("Retry-After = %q, want 1", recorder.Header().Get("Retry-After"))
	}
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	var response g.ToolsRes
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode tools concurrency response: %v", err)
	}
	if response.Status != "false" || response.Error != "Too Many Tool Requests" {
		t.Fatalf("tools concurrency response = %#v", response)
	}
	if got := recorder.Result().Header.Get("Content-Length"); got != fmt.Sprint(recorder.Body.Len()) {
		t.Fatalf("tools concurrency committed Content-Length = %q, want %d", got, recorder.Body.Len())
	}
}

func TestToolsEndpointReleasesSlotWhenRequestIsCanceled(t *testing.T) {
	oldConfig := g.ConfigSnapshot()
	oldSlots := toolRequestSlots
	toolRequestSlots = make(chan struct{}, maxConcurrentTools)
	g.SetConfig(g.Config{Authiplist: "", Toollimit: 0})
	defer func() {
		toolRequestSlots = oldSlots
		g.SetConfig(oldConfig)
	}()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequest(http.MethodGet, "/api/tools.json?t=127.0.0.1", nil).WithContext(ctx)
	recorder := httptest.NewRecorder()
	newHTTPServer(":8899", newAppHandler()).Handler.ServeHTTP(recorder, request)

	if occupied := len(toolRequestSlots); occupied != 0 {
		t.Fatalf("occupied tool request slots = %d, want 0 after cancellation", occupied)
	}
	if !acquireToolRequest() {
		t.Fatal("tool request slot was not reusable after cancellation")
	}
	releaseToolRequest()
}

func TestNewHTTPServerTimeouts(t *testing.T) {
	server := newHTTPServer(":8899", http.NewServeMux())
	if server.ReadHeaderTimeout <= 0 || server.ReadTimeout <= 0 || server.WriteTimeout <= 0 || server.IdleTimeout <= 0 {
		t.Fatalf("server timeouts must all be positive: %#v", server)
	}
	if server.MaxHeaderBytes <= 0 {
		t.Fatalf("MaxHeaderBytes must be positive")
	}
}

func TestNewServerUsesConfiguredPort(t *testing.T) {
	g.CfgLock.Lock()
	oldPort := g.Cfg.Port
	g.Cfg.Port = 19091
	g.CfgLock.Unlock()
	defer func() {
		g.CfgLock.Lock()
		g.Cfg.Port = oldPort
		g.CfgLock.Unlock()
	}()

	server := NewServer()
	if server.Addr != ":19091" {
		t.Fatalf("server address = %q, want :19091", server.Addr)
	}
	if server.Handler == nil {
		t.Fatal("server handler must be configured")
	}
}
