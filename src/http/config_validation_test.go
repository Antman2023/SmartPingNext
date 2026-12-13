package http

import (
	"encoding/json"
	"testing"

	"smartping/src/g"
	"smartping/src/static"
)

func validTestConfig() g.Config {
	return g.Config{
		Port: 8899,
		Name: "local",
		Addr: "127.0.0.1",
		Mode: map[string]string{"Type": "local"},
		Base: map[string]int{
			"Timeout": 5,
			"Refresh": 1,
			"Archive": 30,
		},
		Topology: map[string]string{
			"Tline":       "1",
			"Tsymbolsize": "70",
		},
		Network: map[string]g.NetworkMember{
			"127.0.0.1": {Name: "local", Addr: "127.0.0.1"},
		},
	}
}

func TestValidateConfigAcceptsValidConfig(t *testing.T) {
	if err := validateConfig(validTestConfig()); err != nil {
		t.Fatalf("validateConfig returned error: %v", err)
	}
}

func TestValidateConfigAcceptsEmbeddedDefaultConfig(t *testing.T) {
	data, err := static.Files.ReadFile("conf/config-base.json")
	if err != nil {
		t.Fatalf("read embedded config: %v", err)
	}
	var config g.Config
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatalf("decode embedded config: %v", err)
	}
	if err := validateConfig(config); err != nil {
		t.Fatalf("embedded default config should be valid: %v", err)
	}
}

func TestValidateConfigRejectsInvalidReferencesAndLimits(t *testing.T) {
	tests := map[string]func(*g.Config){
		"non numeric topology size": func(config *g.Config) {
			config.Topology["Tsymbolsize"] = "large"
		},
		"non finite topology size": func(config *g.Config) {
			config.Topology["Tsymbolsize"] = "NaN"
		},
		"address with whitespace": func(config *g.Config) {
			config.Addr = " 127.0.0.1"
		},
		"IPv4-mapped local address": func(config *g.Config) {
			config.Addr = "::ffff:127.0.0.1"
			config.Network = map[string]g.NetworkMember{
				config.Addr: {Name: "local", Addr: config.Addr},
			}
		},
		"non-decimal topology size": func(config *g.Config) {
			config.Topology["Tsymbolsize"] = "0x1p4"
		},
		"network key mismatch": func(config *g.Config) {
			config.Network["127.0.0.1"] = g.NetworkMember{Name: "local", Addr: "127.0.0.2"}
		},
		"missing self node": func(config *g.Config) {
			config.Addr = "127.0.0.2"
		},
		"missing ping target": func(config *g.Config) {
			member := config.Network["127.0.0.1"]
			member.Ping = []string{"192.0.2.1"}
			config.Network["127.0.0.1"] = member
		},
		"duplicate topology target": func(config *g.Config) {
			config.Network["192.0.2.1"] = g.NetworkMember{Name: "remote", Addr: "192.0.2.1"}
			member := config.Network["127.0.0.1"]
			rule := map[string]string{
				"Name":        "remote",
				"Addr":        "192.0.2.1",
				"Thdchecksec": "600",
				"Thdloss":     "30",
				"Thdavgdelay": "200",
				"Thdoccnum":   "2",
			}
			member.Topology = []map[string]string{rule, rule}
			config.Network["127.0.0.1"] = member
		},
		"invalid auth IP": func(config *g.Config) {
			config.Authiplist = "127.0.0.1,invalid"
		},
		"unsupported mapping carrier": func(config *g.Config) {
			config.Chinamap = map[string]map[string][]string{
				"北京": {"cernet": {"192.0.2.1"}},
			}
		},
		"excessive ping count": func(config *g.Config) {
			config.Base["PingCount"] = 1000000
		},
		"invalid cloud endpoint": func(config *g.Config) {
			config.Mode = map[string]string{"Type": "cloud", "Endpoint": "file:///etc/passwd"}
		},
		"cloud endpoint credentials": func(config *g.Config) {
			config.Mode = map[string]string{"Type": "cloud", "Endpoint": "https://user:secret@example.com/config.json"}
		},
		"cloud endpoint empty credentials": func(config *g.Config) {
			config.Mode = map[string]string{"Type": "cloud", "Endpoint": "https://@example.com/config.json"}
		},
		"cloud endpoint fragment": func(config *g.Config) {
			config.Mode = map[string]string{"Type": "cloud", "Endpoint": "https://example.com/config.json#private"}
		},
		"cloud endpoint zero port": func(config *g.Config) {
			config.Mode = map[string]string{"Type": "cloud", "Endpoint": "https://example.com:0/config.json"}
		},
		"cloud endpoint port above maximum": func(config *g.Config) {
			config.Mode = map[string]string{"Type": "cloud", "Endpoint": "https://example.com:65536/config.json"}
		},
		"zero port": func(config *g.Config) {
			config.Port = 0
		},
		"port above maximum": func(config *g.Config) {
			config.Port = 65536
		},
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			config := validTestConfig()
			mutate(&config)
			if err := validateConfig(config); err == nil {
				t.Fatalf("validateConfig should reject %s", name)
			}
		})
	}
}

func TestValidateConfigAcceptsCloudEndpointPortBounds(t *testing.T) {
	for _, endpoint := range []string{
		"https://example.com/config.json",
		"http://example.com:1/config.json",
		"https://example.com:65535/config.json",
	} {
		t.Run(endpoint, func(t *testing.T) {
			config := validTestConfig()
			config.Mode = map[string]string{"Type": "cloud", "Endpoint": endpoint}
			if err := validateConfig(config); err != nil {
				t.Fatalf("validateConfig rejected valid cloud endpoint %q: %v", endpoint, err)
			}
		})
	}
}

func TestValidateConfigAcceptsValidTopologyRule(t *testing.T) {
	config := validTestConfig()
	config.Network["192.0.2.1"] = g.NetworkMember{Name: "remote", Addr: "192.0.2.1"}
	member := config.Network["127.0.0.1"]
	member.Ping = []string{"192.0.2.1"}
	member.Topology = []map[string]string{{
		"Name":        "remote",
		"Addr":        "192.0.2.1",
		"Thdchecksec": "900",
		"Thdloss":     "30",
		"Thdavgdelay": "200",
		"Thdoccnum":   "3",
	}}
	config.Network["127.0.0.1"] = member

	if err := validateConfig(config); err != nil {
		t.Fatalf("validateConfig returned error: %v", err)
	}
}

func TestValidateConfigRejectsNonMinuteTopologyWindow(t *testing.T) {
	config := validTestConfig()
	config.Network["192.0.2.1"] = g.NetworkMember{Name: "remote", Addr: "192.0.2.1"}
	member := config.Network["127.0.0.1"]
	member.Topology = []map[string]string{{
		"Name":        "remote",
		"Addr":        "192.0.2.1",
		"Thdchecksec": "61",
		"Thdloss":     "30",
		"Thdavgdelay": "200",
		"Thdoccnum":   "3",
	}}
	config.Network["127.0.0.1"] = member

	if err := validateConfig(config); err == nil {
		t.Fatalf("validateConfig should reject a topology window that is not a multiple of 60 seconds")
	}
}

func TestValidateConfigRejectsImpossibleTopologyOccurrenceCount(t *testing.T) {
	config := validTestConfig()
	config.Network["192.0.2.1"] = g.NetworkMember{Name: "remote", Addr: "192.0.2.1"}
	member := config.Network["127.0.0.1"]
	member.Topology = []map[string]string{{
		"Name":        "remote",
		"Addr":        "192.0.2.1",
		"Thdchecksec": "120",
		"Thdloss":     "30",
		"Thdavgdelay": "200",
		"Thdoccnum":   "3",
	}}
	config.Network["127.0.0.1"] = member

	if err := validateConfig(config); err == nil {
		t.Fatalf("validateConfig should reject an occurrence count greater than the window sample count")
	}
}

func TestIPv6NodeConfigurationAndProxy(t *testing.T) {
	cfg := validTestConfig()
	cfg.Addr = "2001:0DB8::1"
	cfg.Network[cfg.Addr] = g.NetworkMember{Name: "local6", Addr: cfg.Addr, Ping: []string{"127.0.0.1"}}
	member := cfg.Network["127.0.0.1"]
	member.Ping = []string{cfg.Addr}
	member.Topology = []map[string]string{{"Name": "local6", "Addr": cfg.Addr, "Thdchecksec": "900", "Thdloss": "30", "Thdavgdelay": "200", "Thdoccnum": "3"}}
	cfg.Network[member.Addr] = member
	cfg.Chinamap = map[string]map[string][]string{"Shanghai": {"ctcc": {"2001:db8::2"}}}
	if err := validateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	withProxyConfig(cfg, func() {
		target, err := validateProxyTarget("http://[2001:db8::1]:8899/api/ping.json?ip=2001%3A0DB8%3A%3A1")
		if err != nil || target.Query().Get("ip") != cfg.Addr {
			t.Fatalf("IPv6 proxy %v %v", target, err)
		}
		if _, err := validateProxyTarget("http://[2001:db8::2]:8899/api/config.json"); err == nil {
			t.Fatal("accepted unconfigured host")
		}
	})
	for _, addr := range []string{"2001:db8:0:0:0:0:0:1", "[::1]", "fe80::1%eth0", "1::2::3", "::ffff:c000:201"} {
		cfg.Network[addr] = g.NetworkMember{Name: "invalid", Addr: addr}
		if err := validateConfig(cfg); err == nil {
			t.Errorf("accepted duplicate or invalid address %s", addr)
		}
		delete(cfg.Network, addr)
	}
}
