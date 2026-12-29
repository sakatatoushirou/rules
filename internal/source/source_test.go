package source

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sakatatoushirou/rules/internal/rules"
)

func TestMixedCIDR(t *testing.T) {
	src := Text{Name: "test"}
	got, err := src.Parse([]byte(" # comment\n192.168.0.0/16\r\n2001:db8::1/128 # host\n"))
	if err != nil || len(got) != 2 || got[0].Kind != rules.IPv4 || got[1].Kind != rules.IPv6 {
		t.Fatalf("%v %v", got, err)
	}
	src.Kind = rules.IPv6
	for _, bad := range []string{"192.168.0.0/16", "dns.jd.com", "2408:4001::/129", "# empty", "<html>"} {
		if _, err := src.Parse([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestStatusHandling(t *testing.T) {
	for _, code := range []int{404, 429, 502} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }))
		_, retry, err := download(srv.URL)
		srv.Close()
		if err == nil || retry != (code != 404) {
			t.Errorf("status %d retry %v err %v", code, retry, err)
		}
	}
}
