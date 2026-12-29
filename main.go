package main

import (
	"flag"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sakatatoushirou/rules/internal/format"
	"github.com/sakatatoushirou/rules/internal/rules"
	"github.com/sakatatoushirou/rules/internal/source"
)

func main() {
	data := flag.String("data", "domain-list-community/data", "V2Fly data directory")
	custom := flag.String("custom", "custom", "additional lists")
	out := flag.String("out", "release", "new output directory")
	prev := flag.String("previous", "", "check subscription paths against previous release")
	flag.Parse()
	if err := build(*data, *custom, *out, *prev, source.Fetch); err != nil {
		log.Fatal(err)
	}
}

func build(data, custom, out, previous string, fetch func(string) ([]byte, error)) error {
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		return fmt.Errorf("output must be a new directory: %s", out)
	}
	lists, err := rules.Build(data, custom)
	if err != nil {
		return err
	}
	if err := validateLists(lists); err != nil {
		return err
	}
	output := map[string]format.List{}
	for name, set := range lists {
		base, _, _ := strings.Cut(name, "@")
		output[name] = format.List{
			Source:     "https://github.com/v2fly/domain-list-community/tree/master/data/" + base,
			Rules:      slices.Collect(maps.Keys(set)),
			Direct:     name == "cn" || name == "geolocation-!cn@cn",
			ExactFirst: name == "cn" || name == "geolocation-!cn",
		}
	}
	for _, src := range source.Texts {
		if _, ok := output[src.Name]; ok {
			return fmt.Errorf("duplicate list %s", src.Name)
		}
		body, err := fetch(src.URL)
		if err != nil {
			return err
		}
		entries, err := src.Parse(body)
		if err != nil {
			return err
		}
		output[src.Name] = format.List{Source: src.URL, Rules: entries, IP: src.Kind != rules.Suffix, Direct: true}
	}

	// Keep incomplete output out of both the working tree and the published directory.
	tmp, err := os.MkdirTemp(filepath.Dir(out), ".rules-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for _, client := range format.Clients {
		dir := filepath.Join(tmp, string(client))
		if err := os.Mkdir(dir, 0755); err != nil {
			return err
		}
		written, total, skipped := 0, 0, 0
		for name, list := range output {
			buf, n, err := client.Render(list)
			if err != nil {
				return fmt.Errorf("%s/%s: %w", client, name, err)
			}
			skipped += n
			if len(buf) == 0 {
				log.Printf("%s/%s: skipped unsupported-only list", client, name)
				continue
			}
			written++
			if err := os.WriteFile(filepath.Join(dir, name+".txt"), buf, 0644); err != nil {
				return err
			}
			total += len(list.Rules) - n
		}
		log.Printf("%s: %d lists, %d rules, %d unsupported occurrences (including nested lists)", client, written, total, skipped)
	}
	for _, db := range source.Binaries {
		body, err := fetch(db.URL)
		if err != nil {
			return err
		}
		if err := db.Validate(body); err != nil {
			return err
		}
		for _, name := range db.Paths {
			if err := os.WriteFile(filepath.Join(tmp, name), body, 0644); err != nil {
				return err
			}
		}
	}
	if previous != "" {
		if err := checkPaths(previous, tmp); err != nil {
			return err
		}
	}
	return os.Rename(tmp, out)
}

func validateLists(lists rules.Lists) error {
	for _, name := range []string{"cn", "geolocation-!cn", "geolocation-!cn@cn", "cn@!cn", "category-ads", "category-ads-all", "category-telemetry"} {
		if len(lists[name]) == 0 {
			return fmt.Errorf("missing critical list %s", name)
		}
	}
	for name, set := range lists {
		base, _, _ := strings.Cut(name, "@")
		if base != "category-ads" && base != "category-ads-all" && base != "category-telemetry" && base != "category-ads-and-telemetry" {
			continue
		}
		for _, domain := range []string{"apple.com", "baidu.com", "google.com", "amazon.com", "microsoft.com", "jd.com"} {
			if set[rules.Rule{Kind: rules.Suffix, Value: domain}] {
				return fmt.Errorf("%s unexpectedly covers %s", name, domain)
			}
		}
	}
	return nil
}

// Compare against the last published inventory, never copy stale rule content.
func checkPaths(previous, next string) error {
	for _, client := range format.Clients {
		dir := filepath.Join(previous, string(client))
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			return fmt.Errorf("empty previous directory %s", dir)
		}
		for _, f := range entries {
			name := filepath.Join(string(client), f.Name())
			info, err := os.Stat(filepath.Join(next, name))
			if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
				return fmt.Errorf("missing or empty subscription: %s", name)
			}
			switch f.Name() {
			case "cn.txt", "geolocation-!cn.txt", "cn-ips.txt", "cn6-ips.txt":
				old, err := f.Info()
				if err != nil {
					return err
				}
				if info.Size()*2 < old.Size() {
					return fmt.Errorf("%s shrank by more than half", name)
				}
			}
		}
	}
	return nil
}
