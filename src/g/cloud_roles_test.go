package g

import (
	"errors"
	"slices"
	"testing"
)

func TestSubscriberPool(t *testing.T) {
	const home, publisher, alias, other = "203.0.113.9", "192.0.2.1", "2001:db8::8", "192.0.2.3"
	const url = "https://example.org/config"
	remote := Config{Addr: publisher, Mode: map[string]string{"Role": "managed", "KeepLocalTopology": "true"},
		Base:     map[string]int{"Timeout": 3, "Refresh": 1, "Archive": 10},
		Topology: map[string]string{"Tline": "2", "Tsymbolsize": "20"},
		Network: map[string]NetworkMember{
			publisher:   {Addr: publisher, Name: "Publisher", Ping: []string{"127.0.0.2", other}, Topology: []map[string]string{{"Addr": "::1"}}},
			"127.0.0.2": {Addr: "127.0.0.2", Name: "Pair", AlternateAddr: alias, Smartping: true},
			"::1":       {Addr: "::1", Name: "Loop", Smartping: true},
			other:       {Addr: other, Name: "External"},
		}}
	current := Config{Name: "New", Addr: home, Port: 8899, Mode: map[string]string{"Role": "subscriber", "KeepLocalPing": "true"}, Network: map[string]NetworkMember{home: {Addr: home, Name: "New"}}}
	c, err := resolveCloudWithDefaults(current, remote, url, true)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.Network[home].Ping, []string{publisher, alias}) || len(c.Network) != 4 || c.Network[alias].Addr != alias || len(c.Network[publisher].Topology) != 0 || !slices.Equal(c.Network[publisher].Ping, []string{other}) {
		t.Fatalf("bad pool %+v", c.Network)
	}
	if c.Mode["Role"] != "subscriber" || c.Mode["KeepLocalTopology"] != "" || len(remote.Network[publisher].Ping) != 2 {
		t.Fatal("publisher changed preferences or original data")
	}
	self := c.Network[home]
	self.Ping = []string{}
	c.Network[home] = self
	synced, err := resolveCloud(c, remote, url)
	if err != nil || len(synced.Network[home].Ping) != 0 {
		t.Fatal("empty selection reseeded", err)
	}
	current.Addr = alias
	if _, err := resolveCloud(current, remote, url); !errors.Is(err, errCloudConflict) {
		t.Fatal("registered alternate subscribed", err)
	}
	current.Addr = home
	current.Mode["Role"] = "managed"
	if _, err := resolveCloud(current, remote, url); !errors.Is(err, errCloudIdentity) {
		t.Fatal("missing managed identity accepted", err)
	}
	current.Mode["Role"] = "unknown"
	if _, err := resolveCloud(current, remote, url); err == nil {
		t.Fatal("invalid role accepted")
	}
}

func TestSubscriptionSeedsNodeOrderOnce(t *testing.T) {
	const home, a, a6, b, b6 = "127.0.0.1", "192.0.2.1", "2001:db8::1", "192.0.2.2", "2001:db8::2"
	const url = "https://example.org/config"
	remote := Config{Addr: a, Base: map[string]int{"Timeout": 3, "Refresh": 1, "Archive": 10},
		Topology: map[string]string{"Tline": "2", "Tsymbolsize": "20"},
		Network: map[string]NetworkMember{
			a:  {Addr: a, AlternateAddr: a6, Name: "A", Order: 2},
			b6: {Addr: b6, AlternateAddr: b, Name: "B", Order: 1, Smartping: true},
		}}
	current := Config{Name: "Router", Addr: home, Port: 8899, Mode: map[string]string{"Role": "subscriber", "KeepLocalPing": "true", "KeepLocalOrder": "true"}, Network: map[string]NetworkMember{home: {Addr: home, Name: "Router"}}}
	first, err := resolveCloudWithDefaults(current, remote, url, true)
	if err != nil {
		t.Fatal(err)
	}
	if first.Network[b6].Order != 1 || first.Network[a].Order != 2 || !slices.Equal(first.Network[home].Ping, []string{b, b6, a, a6}) {
		t.Fatalf("wrong initial order %+v", first.Network)
	}
	for _, tc := range []struct {
		rank    int
		initial bool
	}{{1, true}, {1, false}, {0, false}} {
		for ip, rank := range map[string]int{a: tc.rank, b6: 2 * tc.rank} {
			n := first.Network[ip]
			n.Order = rank
			first.Network[ip] = n
		}
		next, err := resolveCloudWithDefaults(first, remote, url, tc.initial)
		if err != nil || next.Network[a].Order != tc.rank || next.Network[b6].Order != 2*tc.rank {
			t.Fatalf("local order lost %+v %v", next.Network, err)
		}
	}
}
