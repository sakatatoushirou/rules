package format

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sakatatoushirou/rules/internal/rules"
)

type Client string

const (
	Clash Client = "clash"
	Loon  Client = "loon"
	QX    Client = "qx"
	Surge Client = "surge"
)

var Clients = []Client{Clash, Loon, QX, Surge}

func (c Client) line(r rules.Rule, policy string) string {
	switch c {
	case Clash:
		v := r.Value
		if r.Kind == rules.Suffix {
			v = "+." + v
		}
		return fmt.Sprintf("  - %q", v)
	case Surge:
		switch r.Kind {
		case rules.Full:
			return r.Value
		case rules.Suffix:
			return "." + r.Value
		}
		fallthrough
	case Loon:
		switch r.Kind {
		case rules.Full:
			return "DOMAIN," + r.Value
		case rules.Suffix:
			return "DOMAIN-SUFFIX," + r.Value
		case rules.Keyword:
			return "DOMAIN-KEYWORD," + r.Value
		case rules.IPv4:
			return "IP-CIDR," + r.Value
		case rules.IPv6:
			return "IP-CIDR6," + r.Value
		}
	case QX:
		var typ string
		switch r.Kind {
		case rules.Full:
			typ = "host"
		case rules.Suffix:
			typ = "host-suffix"
		case rules.Keyword:
			typ = "host-keyword"
		case rules.IPv4:
			typ = "ip-cidr"
		case rules.IPv6:
			typ = "ip6-cidr"
		}
		return typ + ", " + r.Value + ", " + policy
	}
	return ""
}

type List struct {
	Source     string
	Rules      []rules.Rule
	IP         bool
	Direct     bool
	ExactFirst bool
}

// Keep Clash domain providers and Surge DOMAIN-SET files domain-only.
// URL regexes do not have the same semantics as V2Fly hostname regexes.
func (c Client) Render(l List) ([]byte, int, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "# Generated from %s\n\n", l.Source)
	if c == Clash {
		behavior := "domain"
		if l.IP {
			behavior = "ipcidr"
		}
		fmt.Fprintf(&b, "# Behavior: %s\n\npayload:\n", behavior)
	}
	policy := "proxy"
	if l.Direct {
		policy = "direct"
	}
	skipped := 0
	var primary, secondary []string
	for _, r := range l.Rules {
		if r.Kind == rules.Regex || (r.Kind == rules.Keyword && (c == Clash || c == Surge)) {
			skipped++
			continue
		}
		switch r.Kind {
		case rules.Full, rules.Suffix, rules.Keyword, rules.IPv4, rules.IPv6:
		default:
			return nil, 0, fmt.Errorf("unknown kind %q", r.Kind)
		}
		if l.IP != (r.Kind == rules.IPv4 || r.Kind == rules.IPv6) {
			return nil, 0, fmt.Errorf("unexpected %s in %s", r.Kind, l.Source)
		}
		line := c.line(r, policy)
		if line == "" {
			return nil, 0, fmt.Errorf("no %s representation for %s", c, r.Kind)
		}
		if l.ExactFirst && r.Kind != rules.Full {
			secondary = append(secondary, line)
		} else {
			primary = append(primary, line)
		}
	}
	if skipped > 0 && skipped == len(l.Rules) {
		return nil, skipped, nil
	}
	if len(l.Rules) == 0 {
		return nil, skipped, fmt.Errorf("no supported rules for %s", c)
	}
	// Match the historical per-client ordering, preserving IP source order.
	for _, group := range [][]string{primary, secondary} {
		if !l.IP {
			slices.Sort(group)
		}
		for _, line := range group {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return []byte(b.String()), skipped, nil
}
