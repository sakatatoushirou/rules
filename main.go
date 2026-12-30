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
	prev := flag.String("previous", "", "check for abnormal shrinkage against previous release")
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
		if err := checkSizes(previous, tmp); err != nil {
			return err
		}
	}
	return os.Rename(tmp, out)
}

func validateLists(lists rules.Lists) error {
	if len(lists) == 0 {
		return fmt.Errorf("no domain rules generated")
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

// Renamed and removed upstream lists are expected. Only compare the size
// of major lists that exist in both releases and guard against a mass loss.
func checkSizes(previous, next string) error {
	for _, client := range format.Clients {
		oldDir, newDir := filepath.Join(previous, string(client)), filepath.Join(next, string(client))
		oldFiles, err := os.ReadDir(oldDir)
		if err != nil {
			return err
		}
		newFiles, err := os.ReadDir(newDir)
		if err != nil {
			return err
		}
		if len(newFiles)*2 < len(oldFiles) {
			return fmt.Errorf("%s lost more than half its files", client)
		}
		for _, name := range []string{"cn.txt", "geolocation-!cn.txt", "cn-ips.txt", "cn6-ips.txt"} {
			old, err := os.Stat(filepath.Join(oldDir, name))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			current, err := os.Stat(filepath.Join(newDir, name))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			if current.Size()*2 < old.Size() {
				return fmt.Errorf("%s/%s shrank by more than half", client, name)
			}
		}
	}
	return nil
}
