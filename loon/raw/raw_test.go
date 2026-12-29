package raw

import "testing"

func TestFormatRule(t *testing.T) {
	for _, tc := range []struct {
		behavior string
		line     string
		want     string
	}{
		{"ipcidr", "2408:4001::/32", "IP-CIDR6,2408:4001::/32"},
		{"ipcidr", "2001:db8::1/128", "IP-CIDR6,2001:db8::1/128"},
		{"ipcidr", "192.168.0.0/16", "IP-CIDR,192.168.0.0/16"},
		{"domain", "apple.com", "DOMAIN-SUFFIX,apple.com"},
		{"domain", "domain:apple.com", "DOMAIN-SUFFIX,apple.com"},
		{"domain", "dns.jd.com", "DOMAIN-SUFFIX,dns.jd.com"},
		{"domain", "full:dns.jd.com", "DOMAIN,dns.jd.com"},
		{"domain", "keyword:apple", ""},
	} {
		source := Raw{Behavior: tc.behavior}
		if got := source.formatRule(tc.line); got != tc.want {
			t.Errorf("formatRule(%q) = %q, want %q", tc.line, got, tc.want)
		}
	}
}
