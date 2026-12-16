package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"smartping/src/g"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCloudControlsProtectEndpointAndOnlySyncWrites(t *testing.T) {
	old, root, client, attempts := g.ConfigSnapshot(), g.Root, g.HttpClient, configPasswordAttempts
	defer func() { g.SetConfig(old); g.Root, g.HttpClient, configPasswordAttempts = root, client, attempts }()
	configPasswordAttempts = newPasswordAttemptTracker()
	g.Root = t.TempDir()
	if err := os.Mkdir(filepath.Join(g.Root, "conf"), 0700); err != nil {
		t.Fatal(err)
	}
	local := validTestConfig()
	local.Password = "control-password"
	var requests atomic.Int32
	remote := validTestConfig()
	remote.Base["Timeout"] = 9
	member := remote.Network[remote.Addr]
	member.Order = 1
	remote.Network[remote.Addr] = member
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path == "/bad" {
			http.Error(w, "private error", 500)
			return
		}
		_ = json.NewEncoder(w).Encode(remote)
	}))
	defer server.Close()
	g.HttpClient = server.Client()
	endpoint := server.URL + "/?secret=private"
	local.Mode = map[string]string{"Type": "cloud", "Endpoint": endpoint}
	g.SetConfig(local)
	handler := newAppHandler()
	call := func(method, path string, form url.Values) string {
		req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, req)
		body := recorder.Body.String()
		if strings.Contains(body, "private") || strings.Contains(body, local.Password) {
			t.Fatal("private data in API response")
		}
		return body
	}
	var public g.Config
	if err := json.Unmarshal([]byte(call("GET", "/api/config.json", nil)), &public); err != nil {
		t.Fatal(err)
	}
	if public.Mode["EndpointConfigured"] != "true" || public.Mode["Endpoint"] != "" {
		t.Fatal("missing redaction")
	}
	action := func(kind, password, endpoint string) bool {
		var result map[string]string
		body := call("POST", "/api/cloud.json", url.Values{"password": {password}, "action": {kind}, "endpoint": {endpoint}})
		if err := json.Unmarshal([]byte(body), &result); err != nil {
			t.Fatal(err)
		}
		return result["status"] == "true"
	}
	if action("sync", "wrong", "") || requests.Load() != 0 {
		t.Fatal("invalid password initiated sync")
	}
	if action("test", local.Password, server.URL+"/bad") {
		t.Fatal("accepted invalid endpoint")
	}
	if !action("test", local.Password, "") || requests.Load() != 2 {
		t.Fatal("test failed")
	}
	path := filepath.Join(g.Root, "conf", "config.json")
	if _, err := os.Stat(path); !os.IsNotExist(err) || g.ConfigSnapshot().Base["Timeout"] != 5 {
		t.Fatal("test applied settings")
	}
	if !action("sync", local.Password, "") {
		t.Fatal("manual sync failed")
	}
	saved := g.ConfigSnapshot()
	if saved.Mode["Status"] != "true" || saved.Mode["LastSuccTime"] == "" || saved.Base["Timeout"] != 9 || saved.Network[local.Addr].Order != 1 {
		t.Fatalf("sync did not publish settings")
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "private") {
		t.Fatal("missing stored endpoint")
	}
	prepareWebMode(public.Mode)
	if public.Mode["Endpoint"] != endpoint || public.Mode["EndpointConfigured"] != "" {
		t.Fatal("masked save lost endpoint")
	}
}

func TestTemplateSubscriber(t *testing.T) {
	old, root, client, attempts := g.ConfigSnapshot(), g.Root, g.HttpClient, configPasswordAttempts
	defer func() { g.SetConfig(old); g.Root, g.HttpClient, configPasswordAttempts = root, client, attempts }()
	configPasswordAttempts = newPasswordAttemptTracker()
	g.Root = t.TempDir()
	if err := os.Mkdir(filepath.Join(g.Root, "conf"), 0700); err != nil {
		t.Fatal(err)
	}
	remote := validTestConfig()
	remote.Addr = "192.0.2.8"
	remote.Network = map[string]g.NetworkMember{remote.Addr: {Name: "Singapore", Addr: remote.Addr, AlternateAddr: "2001:db8::8", Smartping: true}}
	remote.ProbeTemplates = []g.ProbeTemplate{{Name: "Home", Ping: []string{remote.Addr, "2001:db8::8"}}, {Name: "Office", Ping: []string{remote.Addr}}}
	var removed atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg := remote
		if removed.Load() {
			cfg.ProbeTemplates = nil
		}
		_ = json.NewEncoder(w).Encode(cfg)
	}))
	defer server.Close()
	g.HttpClient = server.Client()
	local := validTestConfig()
	local.Name = "Router"
	local.Password = "test-password"
	local.Mode = map[string]string{"Type": "cloud", "Endpoint": server.URL}
	g.SetConfig(local)
	handler := newAppHandler()
	call := func(action, template string) (string, []string) {
		form := url.Values{"password": {local.Password}, "action": {action}, "template": {template}}
		req := httptest.NewRequest("POST", "/api/cloud.json", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var result struct {
			Status, Error string
			Templates     []string
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Status != "true" && result.Error == "" {
			t.Fatal(rec.Body.String())
		}
		return result.Error, result.Templates
	}
	if code, names := call("test", ""); code != "cloud_identity" || len(names) != 2 {
		t.Fatal(code, names)
	}
	if code, _ := call("test", "Home"); code != "" {
		t.Fatal(code)
	}
	if len(g.ConfigSnapshot().Network) != len(local.Network) || g.ConfigSnapshot().Mode["Template"] != "" {
		t.Fatal("test modified configuration")
	}
	local.Mode["Template"] = "Home"
	g.SetConfig(local)
	for i := 0; i < 2; i++ {
		if code, _ := call("sync", "Office"); code != "" {
			t.Fatal(code)
		}
		got := g.ConfigSnapshot()
		self := got.Network[local.Addr]
		if len(got.Network) != 2 || got.Name != local.Name || got.Port != local.Port || got.Addr != local.Addr || got.Password != local.Password || self.Smartping || len(self.Ping) != 2 || self.Ping[1] != "2001:db8::8" {
			t.Fatal("incorrect template or identity")
		}
		got.ProbeTemplates[0].Ping[0] = "mutated"
		if g.ConfigSnapshot().ProbeTemplates[0].Ping[0] != remote.Addr {
			t.Fatal("template snapshot aliases state")
		}
	}
	removed.Store(true)
	if code, _ := call("sync", ""); code != "cloud_template" || len(g.ConfigSnapshot().Network[local.Addr].Ping) != 2 {
		t.Fatal("lost saved tasks", code)
	}
}
