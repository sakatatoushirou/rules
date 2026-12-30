package rules

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestSelectiveIncludeBeforePruning(t *testing.T) {
	src := fixture(t, map[string]string{
		"apple":        "apple.com\ndomain:advertising.apple.com @ads\nfull:api.apple.com @ads @cn\nfull:other.apple.com @cn\n",
		"category-ads": "include:apple @ads\n",
		"nested":       "include:category-ads @ads @-cn\n",
		"both":         "include:apple @cn @ads\n",
		"empty":        "include:apple @unused",
		"unrelated":    "notapple.com\ninclude:apple\n",
	})
	got, err := Build(src)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got["empty"]; ok {
		t.Error("unexpected empty selection")
	}
	ad := Rule{Suffix, "advertising.apple.com"}
	api := Rule{Full, "api.apple.com"}
	root := Rule{Suffix, "apple.com"}
	for name, want := range map[string]Set{
		"apple": {root: true}, "category-ads": {ad: true, api: true}, "category-ads@cn": {api: true},
		"nested": {ad: true}, "both": {api: true}, "unrelated": {root: true, Rule{Suffix, "notapple.com"}: true},
	} {
		if !reflect.DeepEqual(got[name], want) {
			t.Errorf("%s = %v, want %v", name, got[name], want)
		}
	}
}

func TestUpstreamRegionAndTagSelection(t *testing.T) {
	src := fixture(t, map[string]string{
		"tencent":           "qq.com\nfull:wetv.qq.com @!cn",
		"geolocation-cn":    "include:tencent @-!cn\nshared.test",
		"cn":                "include:geolocation-cn",
		"category-cn-expat": "include:tencent @!cn",
		"geolocation-!cn":   "apple.com\nfull:cn.apple.com @cn\nshared.test",
		"provider":          "example.org @cn\nads.example.org @ads",
		"category-ads":      "include:provider @ads",
	})
	lists, err := Build(src)
	if err != nil {
		t.Fatal(err)
	}
	wetv := Rule{Full, "wetv.qq.com"}
	for _, name := range []string{"category-cn-expat", "tencent@!cn"} {
		if !lists[name][wetv] {
			t.Errorf("%s missing exact WeTV exception", name)
		}
	}
	for _, name := range []string{"cn", "geolocation-cn", "geolocation-!cn"} {
		if lists[name][wetv] {
			t.Errorf("unexpected WeTV rule in %s", name)
		}
	}
	for _, name := range []string{"cn@!cn", "geolocation-cn@!cn", "category-ads@cn"} {
		if _, exists := lists[name]; exists {
			t.Errorf("synthesized tag list %s", name)
		}
	}
	shared := Rule{Suffix, "shared.test"}
	if !lists["cn"][shared] || !lists["geolocation-!cn"][shared] {
		t.Error("independent source lists must not overwrite each other")
	}
	for host, want := range map[string]string{
		"wetv.qq.com": "category-cn-expat", "foo.wetv.qq.com": "cn", "www.qq.com": "cn", "cn.apple.com": "geolocation-!cn@cn", "www.apple.com": "geolocation-!cn",
	} {
		got := ""
		for _, list := range []string{"geolocation-!cn@cn", "category-cn-expat", "cn", "geolocation-!cn"} {
			r := Rule{Full, host}
			if lists[list][r] || lists[list].hasParent(r) {
				got = list
				break
			}
		}
		if got != want {
			t.Errorf("%s matched %q, want %q", host, got, want)
		}
	}
}

func TestOverlayAndAffiliations(t *testing.T) {
	a := fixture(t, map[string]string{"one": "site.org\n"})
	b := fixture(t, map[string]string{"one": "full:api.example.org @cn &two # custom\n"})
	got, err := Build(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if len(got["one"]) != 2 || !got["two@cn"][Rule{Full, "api.example.org"}] {
		t.Fatal(got)
	}
}

func TestRejectInvalidSources(t *testing.T) {
	for _, tc := range []struct{ input, msg string }{
		{"include:missing", "missing list"}, {"include:root", "cycle"}, {"bad..name", "bad domain"},
		{"x.org @../bad", "bad attribute"}, {"test:example.org", "unknown rule"}, {"regexp:[", "regexp"},
	} {
		_, err := Build(fixture(t, map[string]string{"root": tc.input}))
		if err == nil || !strings.Contains(err.Error(), tc.msg) {
			t.Errorf("%s: %v", tc.input, err)
		}
	}
}
