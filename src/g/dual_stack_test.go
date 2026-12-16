package g

import (
	"context"
	"testing"
)

func TestDualStackCloudRound(t *testing.T) {
	const home = "192.0.2.1"
	const peer = "192.0.2.2"
	const ipv6 = "2001:db8::2"
	cfg := Config{Base: map[string]int{"Timeout": 3, "Refresh": 1, "Archive": 10},
		Topology: map[string]string{"Tline": "2", "Tsymbolsize": "20"},
		Network: map[string]NetworkMember{
			home: {Name: "A", Addr: home, AlternateAddr: "2001:db8::1", Ping: []string{peer, ipv6}},
			peer: {Name: "B", Addr: peer, AlternateAddr: ipv6}},
		Chinamap: map[string]map[string][]string{"北京": {"line:教育网": {peer, ipv6}}}}
	for _, local := range []string{home, "2001:0db8::1"} {
		current := Config{Name: "Router", Addr: local, Port: 8899}
		published := cloudCandidate(current, cfg, "https://example.org/conf")
		if err := ValidateConfig(published); err != nil {
			t.Fatal(err)
		}
		withGlobalConfigState(t, func() {
			SetConfig(published)
			round, err := PingRoundSnapshotContext(context.Background())
			if err != nil || len(round.Targets) != 2 || round.Targets[0].Addr != peer || round.Targets[1].Addr != ipv6 {
				t.Fatalf("wrong destinations %+v %v", round, err)
			}
			if allowed, port := ConfiguredNodeEndpoint("2001:0db8::2", 8899); !allowed || !port {
				t.Fatal("alternate endpoint missing")
			}
		})
	}
	cfg.Name = "Local"
	cfg.Port = 8899
	cfg.Addr = home
	local := cfg.Network[home]
	local.Ping = []string{peer}
	cfg.Network[home] = local
	if err := ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"2001:0db8::1", "::1", "::", "192.0.2.3", "bad"} {
		node := cfg.Network[peer]
		node.AlternateAddr = bad
		cfg.Network[peer] = node
		if err := ValidateConfig(cfg); err == nil {
			t.Fatal("accepted invalid alias", bad)
		}
	}
}
