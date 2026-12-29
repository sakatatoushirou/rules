package rule

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDomainMatching(t *testing.T) {
	file := filepath.Join(t.TempDir(), "domains")
	const data = `apple.com
full:www.apple.com
domain:dl.playstation.net @cn
full:dns.jd.com @cn
`
	if err := os.WriteFile(file, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	set, err := ParseFile(file)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Resolve(map[string]*Ruleset{"domains": set}, "domains")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"":   {"DOMAIN,dns.jd.com", "DOMAIN-SUFFIX,apple.com", "DOMAIN-SUFFIX,dl.playstation.net"},
		"cn": {"DOMAIN,dns.jd.com", "DOMAIN-SUFFIX,dl.playstation.net"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Resolve() = %v, want %v", got, want)
	}
}
