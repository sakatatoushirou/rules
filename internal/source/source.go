package source

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/sakatatoushirou/rules/internal/rules"
)

type Text struct {
	Name, URL string
	Kind      rules.Kind // empty means either IP family
}

var Texts = []Text{
	{"cn-ips", "https://raw.githubusercontent.com/misakaio/chnroutes2/master/chnroutes.txt", rules.IPv4},
	{"cn6-ips", "https://raw.githubusercontent.com/gaoyifan/china-operator-ip/ip-lists/china6.txt", rules.IPv6},
	{"local-ips", "https://gist.githubusercontent.com/Kr328/927492746f728ac0b1c5e4b1660ca260/raw/local-ip-list.txt", ""},
	{"public-dns", "https://gist.githubusercontent.com/Kr328/83120bec98f8596676e916fa3be969c8/raw/public-dns.txt", ""},
	{"public-dns-domain", "https://gist.githubusercontent.com/Kr328/38b9d7907d0e3e9ee1a9bacd99dfa6f4/raw/public-dns-domain.txt", rules.Suffix},
}

type Binary struct {
	URL   string
	Paths []string
}

var Binaries = []Binary{
	{"https://raw.githubusercontent.com/yuumimi/geoip/release/Country.mmdb", []string{"clash/Country.mmdb"}},
	{"https://raw.githubusercontent.com/yuumimi/geoip/release/geoip.dat", []string{"clash/geoip.dat"}},
	{"https://raw.githubusercontent.com/yuumimi/geosite/release/geosite.dat", []string{"clash/geosite.dat"}},
	{"https://raw.githubusercontent.com/yuumimi/chnroutes2mmdb/release/chnroutes.mmdb", []string{"loon/cn.mmdb", "qx/cn.mmdb", "surge/cn.mmdb"}},
}

func (b Binary) Validate(data []byte) error {
	if len(data) < 1024 || (strings.HasSuffix(b.URL, ".mmdb") && !bytes.Contains(data, []byte("\xab\xcd\xefMaxMind.com"))) ||
		(strings.HasSuffix(b.URL, ".dat") && data[0] != 0x0a) {
		return fmt.Errorf("invalid database from %s", b.URL)
	}
	return nil
}

func (t Text) Parse(data []byte) ([]rules.Rule, error) {
	var out []rules.Rule
	for i, s := range strings.Split(string(data), "\n") {
		line, _, _ := strings.Cut(s, "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var r rules.Rule
		if t.Kind == rules.Suffix {
			var err error
			r, err = rules.ParseDomain(line)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %w", t.Name, i+1, err)
			}
		} else {
			p, err := netip.ParsePrefix(line)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %w", t.Name, i+1, err)
			}
			r = rules.Rule{Kind: rules.IPv4, Value: line}
			if p.Addr().Is6() {
				r.Kind = rules.IPv6
			}
			if t.Kind != "" && t.Kind != r.Kind {
				return nil, fmt.Errorf("%s:%d: unexpected IP family", t.Name, i+1)
			}
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty source %s", t.Name)
	}
	return out, nil
}

var client = &http.Client{Timeout: 30 * time.Second}

func download(url string) ([]byte, bool, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, true, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode >= 500 || resp.StatusCode == 429, fmt.Errorf("%s: %s", url, resp.Status)
	}
	const limit = 64 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, true, fmt.Errorf("%s: %w", url, err)
	}
	if len(data) > limit {
		return nil, false, fmt.Errorf("%s exceeds size limit", url)
	}
	return data, false, nil
}

func Fetch(url string) ([]byte, error) {
	for attempt := 1; ; attempt++ {
		data, retry, err := download(url)
		if !retry || attempt == 3 {
			return data, err
		}
		time.Sleep(time.Duration(attempt) * time.Second)
	}
}
