package g

import (
	"slices"
	"testing"
)

func TestCloudLocalPreferences(t *testing.T) {
	const home, peer, v6, added = "127.0.0.1", "10.0.0.2", "2001:db8::2", "10.0.0.3"
	const endpoint = "https://example.org/config"
	published := Config{
		Base:           map[string]int{"Timeout": 3, "Refresh": 1, "Archive": 10},
		Topology:       map[string]string{"Tline": "2", "Tsymbolsize": "20"},
		Mode:           map[string]string{"KeepLocalPing": "true", "KeepLocalOrder": "true"},
		ProbeTemplates: []ProbeTemplate{{Name: "Home", Ping: []string{added}}},
		Network: map[string]NetworkMember{
			peer:  {Name: "Updated", Addr: peer, AlternateAddr: v6, Order: 2, Ping: []string{added}},
			added: {Name: "New", Addr: added, Order: 1},
		}}
	current := Config{Name: "Router", Addr: home, Port: 8899, Mode: map[string]string{"Template": "Home"},
		Network: map[string]NetworkMember{
			home: {Name: "Router", Addr: home, Ping: []string{"10.0.0.4", "2001:0db8::2"}, Order: 2},
			peer: {Name: "Old", Addr: peer, Order: 1},
		}}
	sync := func(local Config) Config {
		t.Helper()
		c, err := resolveCloud(local, published, endpoint)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	defaults := sync(current)
	if defaults.Mode["KeepLocalPing"] != "" || defaults.Mode["KeepLocalOrder"] != "" || !slices.Equal(defaults.Network[home].Ping, []string{added}) || defaults.Network[added].Order != 1 {
		t.Fatal("publisher imposed local preferences")
	}
	current.Mode["KeepLocalOrder"] = "true"
	ordered := sync(current)
	if ordered.Network[home].Order != 2 || ordered.Network[peer].Order != 1 || ordered.Network[added].Order != 0 || !slices.Equal(ordered.Network[home].Ping, []string{added}) {
		t.Fatal("order override affected template or lost rank")
	}
	current.Mode["KeepLocalPing"] = "true"
	c := sync(sync(current))
	if !slices.Equal(c.Network[home].Ping, []string{v6}) || c.Network[peer].Name != "Updated" || !slices.Equal(c.Network[peer].Ping, []string{added}) || c.Network[peer].Order != 1 {
		t.Fatalf("unexpected result %+v", c.Network)
	}
	delete(c.Mode, "KeepLocalOrder")
	self := c.Network[home]
	self.Ping = nil
	c.Network[home] = self
	empty := sync(c)
	if len(empty.Network[home].Ping) != 0 || empty.Network[peer].Order != 2 {
		t.Fatal("empty selection or cloud order lost")
	}
	delete(current.Mode, "Template")
	published.Network[home] = NetworkMember{Name: "Matched", Addr: home, Ping: []string{added}}
	if !slices.Equal(sync(current).Network[home].Ping, []string{v6}) || published.Network[home].Ping[0] != added || published.Network[peer].Order != 2 {
		t.Fatal("direct match failed or publisher changed")
	}
	published.Network[home] = NetworkMember{Name: "Matched", Addr: home, Ping: []string{"10.0.0.99"}}
	if _, err := resolveCloud(current, published, endpoint); err == nil {
		t.Fatal("override masked invalid publisher")
	}
}
