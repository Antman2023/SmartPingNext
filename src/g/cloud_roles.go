package g

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"net"
	"slices"
)

// ApplyCloudSettings verifies a new connection before replacing either the
// persisted or running configuration. Ordinary local edits still work offline.
func ApplyCloudSettings(ctx context.Context, draft Config) error {
	if err := ValidateConfig(draft); err != nil {
		return ErrCloudInvalid
	}
	before, err := ConfigSnapshotContext(ctx)
	if err != nil {
		return err
	}
	newSource := before.Mode["Type"] != "cloud" || before.Addr != draft.Addr ||
		before.Mode["Endpoint"] != draft.Mode["Endpoint"] ||
		before.Mode["Role"] != draft.Mode["Role"] ||
		before.Mode["Template"] != draft.Mode["Template"]
	if !newSource {
		return ApplyConfig(draft)
	}
	downloaded, err := downloadCloudConfig(ctx, draft.Mode["Endpoint"])
	if err != nil {
		return err
	}
	if draft.Mode["Role"] == "subscriber" && before.Mode["Role"] != "subscriber" {
		draft.Mode = maps.Clone(draft.Mode)
		for _, key := range []string{"KeepLocalPing", "KeepLocalTopology", "KeepLocalOrder"} {
			if _, set := draft.Mode[key]; !set && (key != "KeepLocalPing" || draft.Mode["Template"] == "") {
				draft.Mode[key] = "true"
			}
		}
	}
	selected := ""
	if draft.Mode["Role"] == "managed" && draft.Addr != before.Addr && isSubscriber(before) {
		selected = draft.Addr
		// Local overrides belong to the subscriber, not the selected remote row.
		draft.Addr = before.Addr
		if _, ok := draft.Network[before.Addr]; !ok {
			draft.Network = before.Network
		}
	}
	candidate, err := resolveCloudForNode(draft, downloaded, draft.Mode["Endpoint"], true, selected)
	if err != nil {
		return err
	}
	if err = configSaveLock.LockContext(ctx); err != nil {
		return err
	}
	defer configSaveLock.Unlock()
	latest, err := ConfigSnapshotContext(ctx)
	if err != nil {
		return err
	}
	if !cloudConfigEqual(before, latest) || draft.Password != latest.Password {
		return ErrCloudInvalid
	}
	return applyConfigLockedContext(ctx, candidate)
}

// A subscriber does not inherit another machine's loopback identity. Preserve
// a usable second address and remove references to discarded loopback targets.
func subscriptionPool(c *Config, publisher string) ([]string, error) {
	if len(c.Network) == 0 || len(c.Network) > maxConfigNetworkNodes {
		return nil, ErrCloudInvalid
	}
	network := make(map[string]NetworkMember, len(c.Network))
	probes := []string{}
	for addr, node := range c.Network {
		if addr != node.Addr || !validNodeIP(addr) {
			return nil, ErrCloudInvalid
		}
		probe := node.Smartping || addr == publisher
		if net.ParseIP(addr).IsLoopback() {
			if node.AlternateAddr == "" {
				continue
			}
			alias := net.ParseIP(node.AlternateAddr)
			if !validNodeIP(node.AlternateAddr) || alias.IsLoopback() || alias.IsUnspecified() || (alias.To4() == nil) == (net.ParseIP(addr).To4() == nil) {
				return nil, ErrCloudInvalid
			}
			node.Addr, node.AlternateAddr = node.AlternateAddr, ""
		}
		if _, exists := network[node.Addr]; exists {
			return nil, ErrCloudInvalid
		}
		node.Ping = slices.DeleteFunc(slices.Clone(node.Ping), func(ip string) bool { return net.ParseIP(ip).IsLoopback() })
		node.Topology = slices.DeleteFunc(slices.Clone(node.Topology), func(rule map[string]string) bool { return net.ParseIP(rule["Addr"]).IsLoopback() })
		network[node.Addr] = node
		if probe {
			probes = append(probes, node.Addr)
		}
	}
	if len(network) == 0 {
		return nil, ErrCloudInvalid
	}
	c.Network = network
	// Sort primary keys first so a dual-stack probe stays together. Go's
	// JSON map order is the display fallback when two ranks are equal.
	slices.SortFunc(probes, func(a, b string) int {
		rankA := cmp.Or(network[a].Order, maxConfigNetworkNodes+1)
		rankB := cmp.Or(network[b].Order, maxConfigNetworkNodes+1)
		return cmp.Or(cmp.Compare(rankA, rankB), cmp.Compare(a, b))
	})
	defaults := make([]string, 0, len(probes))
	for _, ip := range probes {
		other := network[ip].AlternateAddr
		if other == "" {
			defaults = append(defaults, ip)
			continue
		}
		if net.ParseIP(ip).To4() == nil {
			ip, other = other, ip
		}
		defaults = append(defaults, ip, other)
	}
	return defaults, nil
}

func resolveCloudWithDefaults(current, downloaded Config, endpoint string, initial bool) (Config, error) {
	return resolveCloudForNode(current, downloaded, endpoint, initial, "")
}

func isSubscriber(c Config) bool {
	return c.Mode["Type"] == "cloud" && (c.Mode["Role"] == "subscriber" || c.Mode["Template"] != "")
}

func resolveCloudForNode(current, downloaded Config, endpoint string, initial bool, selected string) (Config, error) {
	identity := current
	if selected != "" {
		if current.Mode["Role"] != "managed" || !validNodeIP(selected) || net.ParseIP(selected).IsLoopback() {
			return Config{}, errCloudIdentity
		}
		identity.Addr = selected
	}
	c := cloudCandidate(identity, downloaded, endpoint)
	if selected != "" && (!c.Network[c.Addr].Smartping || net.ParseIP(c.Addr).IsLoopback()) {
		return Config{}, errCloudIdentity
	}
	role := current.Mode["Role"]
	name := current.Mode["Template"]
	delete(c.Mode, "Role")
	delete(c.Mode, "Template")
	if role != "" {
		c.Mode["Role"] = role
	}
	if err := validateMode(map[string]string{"Type": "cloud", "Endpoint": endpoint, "Role": role, "Template": name}); err != nil {
		return Config{}, ErrCloudInvalid
	}
	var targets []string
	if role == "subscriber" {
		// A public address that matches either address of a registered
		// node is managed, even if its primary address is loopback.
		if _, matched := c.Network[c.Addr]; matched && !net.ParseIP(current.Addr).IsLoopback() {
			return Config{}, errCloudConflict
		}
		c.Addr = current.Addr
		var err error
		targets, err = subscriptionPool(&c, downloaded.Addr)
		if err != nil {
			return Config{}, err
		}
		c.Authiplist = current.Authiplist
	}
	_, matched := c.Network[c.Addr]
	if name != "" || role == "subscriber" {
		if matched {
			return Config{}, errCloudConflict
		}
		if len(c.Network) == 0 {
			return Config{}, ErrCloudInvalid
		}
		if name != "" {
			index := slices.IndexFunc(downloaded.ProbeTemplates, func(p ProbeTemplate) bool { return p.Name == name })
			if index < 0 {
				return Config{}, errCloudTemplate
			}
			targets = cloneStringSlice(downloaded.ProbeTemplates[index].Ping)
			c.Mode["Template"] = name
			c.Network = maps.Clone(c.Network)
		}
		c.Network[c.Addr] = NetworkMember{Name: c.Name, Addr: c.Addr, Ping: targets}
	} else if !matched && len(c.Network) > 0 {
		return Config{}, errCloudIdentity
	}
	if err := ValidateConfig(c); err != nil {
		return Config{}, fmt.Errorf("%w: %w", ErrCloudInvalid, err)
	}
	applyLocalPreferences(&c, current, initial && role == "subscriber")
	if selected != "" && c.Mode["KeepLocalPing"] == "true" {
		self := c.Network[c.Addr]
		self.Ping = slices.DeleteFunc(slices.Clone(self.Ping), func(ip string) bool { return ip == self.Addr || ip == self.AlternateAddr })
		c.Network[c.Addr] = self
	}
	return c, nil
}
