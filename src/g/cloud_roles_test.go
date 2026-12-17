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
