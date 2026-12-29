package format

import (
	"strings"
	"testing"

	"github.com/sakatatoushirou/rules/internal/rules"
)

func TestClients(t *testing.T) {
	for _, tc := range []struct {
		kind                          rules.Kind
		value, clash, loon, qx, surge string
	}{
		{rules.Full, "wetv.qq.com", `  - "wetv.qq.com"`, "DOMAIN,wetv.qq.com", "host, wetv.qq.com, proxy", "wetv.qq.com"},
		{rules.Suffix, "apple.com", `  - "+.apple.com"`, "DOMAIN-SUFFIX,apple.com", "host-suffix, apple.com, proxy", ".apple.com"},
		{rules.IPv6, "2408:4001::/32", `  - "2408:4001::/32"`, "IP-CIDR6,2408:4001::/32", "ip6-cidr, 2408:4001::/32, direct", "IP-CIDR6,2408:4001::/32"},
		{rules.IPv4, "10.0.0.0/8", `  - "10.0.0.0/8"`, "IP-CIDR,10.0.0.0/8", "ip-cidr, 10.0.0.0/8, direct", "IP-CIDR,10.0.0.0/8"},
		{rules.Keyword, "abc", "", "DOMAIN-KEYWORD,abc", "host-keyword, abc, proxy", ""},
		{rules.Regex, "^.*$", "", "", "", ""},
	} {
		ip := tc.kind == rules.IPv4 || tc.kind == rules.IPv6
		for c, want := range map[Client]string{Loon: tc.loon, QX: tc.qx, Surge: tc.surge, Clash: tc.clash} {
			data, skip, err := c.Render(List{Rules: []rules.Rule{{Kind: tc.kind, Value: tc.value}}, IP: ip, Direct: ip})
			if err != nil {
				t.Fatal(err)
			}
			if want == "" {
				if skip != 1 || len(data) != 0 {
					t.Errorf("%s emitted unsupported %s", c, tc.kind)
				}
			} else if skip != 0 || !strings.HasSuffix(string(data), "\n"+want+"\n") {
				t.Errorf("%s got %q, want %q", c, data, want)
			}
		}
	}
}
