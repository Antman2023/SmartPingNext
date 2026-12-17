package g

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"strings"
	"unicode/utf8"
)

type ProbeTemplate struct {
	Name string
	Ping []string
}

var (
	errCloudIdentity = fmt.Errorf("%w: missing local IP", ErrCloudInvalid)
	errCloudTemplate = fmt.Errorf("%w: missing probe template", ErrCloudInvalid)
	errCloudConflict = fmt.Errorf("%w: template conflicts with node", ErrCloudInvalid)
)

func validateTemplates(c Config, aliases map[string]bool) error {
	if len(c.ProbeTemplates) > 64 {
		return errors.New("探测模板数量超过64")
	}
	names := map[string]bool{}
	for _, p := range c.ProbeTemplates {
		if p.Name == "" || strings.TrimSpace(p.Name) != p.Name || utf8.RuneCountInString(p.Name) > 64 || names[p.Name] {
			return errors.New("探测模板名称无效或重复")
		}
		names[p.Name] = true
		if len(p.Ping) == 0 || len(p.Ping) > maxConfigTargetsPerNode {
			return errors.New("探测模板目标数量无效")
		}
		seen := map[string]bool{}
		for _, ip := range p.Ping {
			_, exists := c.Network[ip]
			if (!exists && !aliases[ip]) || seen[ip] || net.ParseIP(ip).IsLoopback() {
				return errors.New("探测模板目标无效或重复")
			}
			seen[ip] = true
		}
	}
	return nil
}

func cloneTemplates(ctx context.Context, src []ProbeTemplate) ([]ProbeTemplate, error) {
	if src == nil {
		return nil, nil
	}
	out := make([]ProbeTemplate, len(src))
	for i, p := range src {
		ips, err := cloneSnapshotStringsContext(ctx, p.Ping)
		if err != nil {
			return nil, err
		}
		out[i] = ProbeTemplate{Name: p.Name, Ping: ips}
	}
	return out, nil
}

// Resolve only a locally selected template. Never let the publisher choose
// a subscriber's identity or mutate the original downloaded network.
func resolveCloud(current, downloaded Config, endpoint string) (Config, error) {
	return resolveCloudWithDefaults(current, downloaded, endpoint, false)
}

// Only the subscriber can opt in. Validate the publisher's data before
// applying overrides, even when a local selection will replace it.
func applyLocalPreferences(c *Config, current Config, initialSubscription bool) {
	for _, key := range []string{"KeepLocalPing", "KeepLocalOrder", "KeepLocalTopology"} {
		delete(c.Mode, key)
		if current.Mode[key] == "true" {
			c.Mode[key] = "true"
		}
	}
	keepPing, keepOrder := c.Mode["KeepLocalPing"] == "true", c.Mode["KeepLocalOrder"] == "true"
	keepTopology := c.Mode["KeepLocalTopology"] == "true"
	if !keepPing && !keepOrder && !keepTopology {
		return
	}

	c.Network = maps.Clone(c.Network)
	// On first subscription, seed an unranked local network from the publisher.
	// Later syncs must respect an explicit reset to unranked order.
	hasLocalOrder := false
	old := make(map[string]NetworkMember, len(current.Network))
	for addr, node := range current.Network {
		hasLocalOrder = hasLocalOrder || node.Order > 0
		old[normalizeIP(addr)] = node
		if node.AlternateAddr != "" {
			old[normalizeIP(node.AlternateAddr)] = node
		}
	}
	addresses := make(map[string]string, len(c.Network))
	for addr, node := range c.Network {
		addresses[normalizeIP(addr)] = addr
		if node.AlternateAddr != "" {
			addresses[normalizeIP(node.AlternateAddr)] = node.AlternateAddr
		}
		if keepOrder && (!initialSubscription || hasLocalOrder) {
			previous, found := old[normalizeIP(addr)]
			if !found && node.AlternateAddr != "" {
				previous = old[normalizeIP(node.AlternateAddr)]
			}
			node.Order = previous.Order // New nodes have no local rank.
			c.Network[addr] = node
		}
	}
	previous, existed := old[normalizeIP(current.Addr)]
	self, exists := c.Network[c.Addr]
	if !existed || !exists {
		return
	}
	if keepPing && !initialSubscription {
		self.Ping = []string{}
		for _, target := range previous.Ping {
			if addr, ok := addresses[normalizeIP(target)]; ok {
				self.Ping = append(self.Ping, addr)
			}
		}
	}
	if keepTopology {
		// Rules reference primary addresses. Never redirect alerts to a different node.
		self.Topology = []map[string]string{}
		for _, rule := range previous.Topology {
			addr := addresses[normalizeIP(rule["Addr"])]
			target, ok := c.Network[addr]
			if !ok || addr == c.Addr {
				continue
			}
			local := maps.Clone(rule)
			local["Addr"], local["Name"] = addr, target.Name
			self.Topology = append(self.Topology, local)
		}
	}
	c.Network[c.Addr] = self
}

func CheckCloudTemplate(ctx context.Context, endpoint string, choice *string, role, selected string) ([]string, error) {
	if err := validateMode(map[string]string{"Type": "cloud", "Endpoint": endpoint}); err != nil {
		return nil, ErrCloudInvalid
	}
	downloaded, err := downloadCloudConfig(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	current, err := ConfigSnapshotContext(ctx)
	if err != nil {
		return nil, err
	}
	if current.Mode == nil {
		current.Mode = map[string]string{}
	}
	if role != "" || choice != nil {
		current.Mode["Role"] = role
	}
	if choice != nil {
		current.Mode["Template"] = *choice
	}
	names := []string{}
	if len(downloaded.ProbeTemplates) <= 64 {
		for _, p := range downloaded.ProbeTemplates {
			if utf8.RuneCountInString(p.Name) <= 64 {
				names = append(names, p.Name)
			}
		}
	}
	_, err = resolveCloudForNode(current, downloaded, endpoint, false, selected)
	return names, err
}
