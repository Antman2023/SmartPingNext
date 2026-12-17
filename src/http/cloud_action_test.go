package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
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

func TestOneStepCloudRoles(t *testing.T) {
	old, root, client, attempts := g.ConfigSnapshot(), g.Root, g.HttpClient, configPasswordAttempts
	defer func() { g.SetConfig(old); g.Root, g.HttpClient, configPasswordAttempts = root, client, attempts }()
	configPasswordAttempts = newPasswordAttemptTracker()
	g.Root = t.TempDir()
	if err := os.Mkdir(filepath.Join(g.Root, "conf"), 0700); err != nil {
		t.Fatal(err)
	}
	const publisher, peer, alias, target = "192.0.2.1", "192.0.2.2", "2001:db8::2", "192.0.2.3"
	remote := validTestConfig()
	remote.Addr = publisher
	delete(remote.Network, "127.0.0.1")
	remote.Network[publisher] = g.NetworkMember{Name: "Publisher", Addr: publisher, Ping: []string{target}}
	remote.Network[peer] = g.NetworkMember{Name: "Peer", Addr: peer, Smartping: true, AlternateAddr: alias}
	remote.Network[target] = g.NetworkMember{Name: "External", Addr: target}
	remote.ProbeTemplates = []g.ProbeTemplate{{Name: "Only", Ping: []string{target}}}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path == "/fail" {
			http.Error(w, "private", 500)
			return
		}
		_ = json.NewEncoder(w).Encode(remote)
	}))
	defer server.Close()
	g.HttpClient = server.Client()
	local := validTestConfig()
	local.Password = "control-password"
	g.SetConfig(local)
	handler := newAppHandler()
	save := func(c g.Config) map[string]string {
		t.Helper()
		data, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		form := url.Values{"config": {string(data)}, "password": {local.Password}}
		req := httptest.NewRequest("POST", "/api/saveconfig.json", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		result := map[string]string{}
		if err = json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(rec.Body.String())
		}
		return result
	}
	draft := local
	draft.Mode = map[string]string{"Type": "cloud", "Role": "managed", "Endpoint": server.URL}
	if got := save(draft); got["info"] != "cloud_identity" || g.ConfigSnapshot().Mode["Type"] != "local" {
		t.Fatalf("unexpected fallback %v", got)
	}
	draft.Mode["Role"] = "subscriber"
	if got := save(draft); got["status"] != "true" || calls.Load() != 2 {
		t.Fatalf("first subscription %v", got)
	}
	synced := g.ConfigSnapshot()
	if synced.Mode["Status"] != "true" || synced.Mode["KeepLocalOrder"] != "true" || synced.Mode["KeepLocalTopology"] != "true" || synced.Mode["KeepLocalPing"] != "true" || len(synced.Network) != 4 || !slices.Equal(synced.Network[local.Addr].Ping, []string{publisher, peer, alias}) {
		t.Fatalf("wrong defaults %+v", synced.Network)
	}
	self := synced.Network[local.Addr]
	self.Ping = []string{target}
	synced.Network[local.Addr] = self
	if got := save(synced); got["status"] != "true" || calls.Load() != 2 {
		t.Fatalf("offline edit %v", got)
	}
	if _, err := g.SaveCloudConfig(server.URL); err != nil || !slices.Equal(g.ConfigSnapshot().Network[local.Addr].Ping, []string{target}) {
		t.Fatal("local selection lost", err)
	}
	file := filepath.Join(g.Root, "conf", "config.json")
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	draft.Mode["Endpoint"] = server.URL + "/fail"
	if got := save(draft); got["info"] != "cloud_http" {
		t.Fatal(got)
	}
	after, err := os.ReadFile(file)
	if err != nil || string(before) != string(after) || g.ConfigSnapshot().Mode["Endpoint"] != server.URL {
		t.Fatal("failed connection changed saved settings")
	}
	draft.Mode["Endpoint"] = server.URL
	draft.Mode["Template"] = "Only"
	if got := save(draft); got["status"] != "true" || !slices.Equal(g.ConfigSnapshot().Network[local.Addr].Ping, []string{target}) {
		t.Fatal(got)
	}
	delete(draft.Mode, "Template")
	draft.Addr = alias
	draft.Network = map[string]g.NetworkMember{alias: {Name: "Alias", Addr: alias}}
	if got := save(draft); got["info"] != "cloud_conflict" {
		t.Fatal(got)
	}
	transition := g.ConfigSnapshot()
	transition.Mode = map[string]string{"Type": "cloud", "Role": "managed", "EndpointConfigured": "true", "KeepLocalPing": "true"}
	transition.Addr = target
	if got := save(transition); got["info"] != "cloud_identity" || g.ConfigSnapshot().Addr != local.Addr {
		t.Fatal("non-probe selected", got)
	}
	transition.Addr = peer
	previous := transition.Network[local.Addr]
	previous.Ping = []string{target, peer, alias}
	transition.Network[local.Addr] = previous
	count := calls.Load()
	if got := save(transition); got["status"] != "true" || calls.Load() != count+1 {
		t.Fatal(got)
	}
	migrated := g.ConfigSnapshot()
	if _, exists := migrated.Network[local.Addr]; exists || migrated.Addr != peer || migrated.Network[peer].AlternateAddr != alias || !slices.Equal(migrated.Network[peer].Ping, []string{target}) || migrated.Mode["Role"] != "managed" {
		t.Fatalf("bad migration %+v", migrated.Network)
	}
	draft.Mode["Role"] = "managed"
	if got := save(draft); got["status"] != "true" || g.ConfigSnapshot().Addr != peer {
		t.Fatal(got)
	}
}
