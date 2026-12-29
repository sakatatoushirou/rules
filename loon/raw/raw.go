package raw

import (
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strings"

	"github.com/kr328/V2rayDomains2Clash/rule"
)

type Raw struct {
	Name      string
	Behavior  string
	SourceUrl string
}

type RuleSet struct {
	*Raw
	Rules []string
}

var raws = []*Raw{
	{
		Name:      "cn-ips",
		Behavior:  "ipcidr",
		SourceUrl: "https://raw.githubusercontent.com/misakaio/chnroutes2/master/chnroutes.txt",
	},
	{
		Name:      "cn6-ips",
		Behavior:  "ipcidr",
		SourceUrl: "https://raw.githubusercontent.com/gaoyifan/china-operator-ip/ip-lists/china6.txt",
	},
	{
		Name:      "local-ips",
		Behavior:  "ipcidr",
		SourceUrl: "https://gist.githubusercontent.com/Kr328/927492746f728ac0b1c5e4b1660ca260/raw/local-ip-list.txt",
	},
	{
		Name:      "public-dns",
		Behavior:  "ipcidr",
		SourceUrl: "https://gist.githubusercontent.com/Kr328/83120bec98f8596676e916fa3be969c8/raw/public-dns.txt",
	},
	{
		Name:      "public-dns-domain",
		Behavior:  "domain",
		SourceUrl: "https://gist.githubusercontent.com/Kr328/38b9d7907d0e3e9ee1a9bacd99dfa6f4/raw/public-dns-domain.txt",
	},
}

func (r *Raw) formatRule(line string) string {
	if r.Behavior == "domain" {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			return ""
		}
		domain := rule.ParseDomain(fields[0])
		if domain == nil || domain.Payload == "" {
			return ""
		}
		if domain.Type == rule.Full {
			return "DOMAIN," + domain.Payload
		}
		return "DOMAIN-SUFFIX," + domain.Payload
	}

	if prefix, err := netip.ParsePrefix(line); err == nil && prefix.Addr().Is6() {
		return "IP-CIDR6," + line
	}
	return "IP-CIDR," + line
}

func LoadRawSources() ([]*RuleSet, error) {
	var result []*RuleSet

	for _, raw := range raws {
		resp, err := http.Get(raw.SourceUrl)
		if err != nil {
			return nil, fmt.Errorf("load %s: %s", raw.Name, err.Error())
		}

		if resp.StatusCode/100 != 2 {
			return nil, fmt.Errorf("load %s: response %s", raw.Name, resp.Status)
		}

		content, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("load %s: %s", raw.Name, err.Error())
		}

		var rules []string

		for _, line := range strings.Split(string(content), "\n") {
			line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
			if line == "" {
				continue
			}

			if formatted := raw.formatRule(line); formatted != "" {
				rules = append(rules, formatted)
			}
		}

		_ = resp.Body.Close()

		result = append(result, &RuleSet{
			Raw:   raw,
			Rules: rules,
		})
	}

	return result, nil
}
