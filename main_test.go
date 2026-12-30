package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sakatatoushirou/rules/internal/source"
)

func TestBuildSubscriptions(t *testing.T) {
	dir := t.TempDir()
	custom := t.TempDir()
	write := func(file, text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for file, data := range map[string]string{
		"cn":                 "include:tencent @-!cn",
		"category-cn-expat":  "include:tencent @!cn",
		"yadro":              "yadro.com\nyadro.ru @telemetry",
		"category-ru":        "include:yadro",
		"tencent":            "qq.com\nfull:wetv.qq.com @!cn",
		"apple":              "apple.com\nadvertising.apple.com @ads\nfull:cn.apple.com @cn",
		"geolocation-!cn":    "include:apple",
		"category-ads":       "include:apple @ads",
		"category-ads-all":   "include:category-ads",
		"category-telemetry": "telemetry.test",
	} {
		write(filepath.Join(dir, file), data)
	}
	write(filepath.Join(custom, "apple"), "full:custom.test")
	calls := map[string]int{}
	fetch := func(url string) ([]byte, error) {
		calls[url]++
		switch {
		case strings.HasSuffix(url, ".mmdb"):
			return append(make([]byte, 1024), []byte("\xab\xcd\xefMaxMind.com")...), nil
		case strings.HasSuffix(url, ".dat"):
			return append([]byte{0x0a}, make([]byte, 1024)...), nil
		case strings.HasSuffix(url, "china6.txt"):
			return []byte("2408:4001::/32"), nil
		case strings.HasSuffix(url, "domain.txt"):
			return []byte("dns.jd.com"), nil
		default:
			return []byte("192.168.0.0/16"), nil
		}
	}
	root := t.TempDir()
	previous := filepath.Join(root, "previous")
	out := filepath.Join(root, "out")
	if err := build(dir, custom, previous, "", fetch); err != nil {
		t.Fatal(err)
	}
	if len(calls) != len(source.Texts)+len(source.Binaries) {
		t.Fatal("missing download")
	}
	for url, n := range calls {
		if n != 1 {
			t.Errorf("%s downloaded %d times", url, n)
		}
	}
	// Upstream moved the only telemetry entry from yadro into category-ru.
	write(filepath.Join(dir, "yadro"), "yadro.com")
	write(filepath.Join(dir, "category-ru"), "include:yadro\nyadro.ru @telemetry")
	if err := build(dir, custom, out, previous, fetch); err != nil {
		t.Fatal(err)
	}
	for file, line := range map[string]string{
		"loon/category-ru@telemetry.txt": "DOMAIN-SUFFIX,yadro.ru",
		"qx/geolocation-!cn@cn.txt":      "host, cn.apple.com, direct",
		"loon/category-cn-expat.txt":     "DOMAIN,wetv.qq.com",
		"surge/cn6-ips.txt":              "IP-CIDR6,2408:4001::/32",
		"qx/cn6-ips.txt":                 "ip6-cidr, 2408:4001::/32, direct",
		"clash/apple.txt":                `  - "custom.test"`,
		"loon/category-ads.txt":          "DOMAIN-SUFFIX,advertising.apple.com",
		"qx/public-dns-domain.txt":       "host-suffix, dns.jd.com, direct",
		"surge/public-dns-domain.txt":    ".dns.jd.com",
	} {
		data, err := os.ReadFile(filepath.Join(out, file))
		if err != nil || !bytes.Contains(data, []byte("\n"+line+"\n")) {
			t.Errorf("%s missing %q: %v", file, line, err)
		}
	}
	for _, client := range []string{"clash", "loon", "qx", "surge"} {
		path := filepath.Join(client, "yadro@telemetry.txt")
		if _, err := os.Stat(filepath.Join(previous, path)); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(out, path)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("obsolete file %s: %v", path, err)
		}
		data, err := os.ReadFile(filepath.Join(out, client, "category-ru@telemetry.txt"))
		if err != nil || !bytes.Contains(data, []byte("yadro.ru")) {
			t.Errorf("missing migrated rule for %s", client)
		}
	}
	write(filepath.Join(previous, "loon", "cn.txt"), strings.Repeat("old rule\n", 200))
	broken := filepath.Join(root, "broken")
	if err := build(dir, custom, broken, previous, fetch); err == nil || !strings.Contains(err.Error(), "shrank") {
		t.Fatalf("size guard: %v", err)
	}
	if _, err := os.Stat(broken); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("partial release published")
	}
	write(filepath.Join(custom, "category-ads"), "apple.com")
	if err := build(dir, custom, broken, "", fetch); err == nil || !strings.Contains(err.Error(), "apple.com") {
		t.Fatalf("ad guard: %v", err)
	}
}
