package rule

import (
	"os"
	"path"
	"strings"
)

// ParseDomain follows V2Fly syntax: only full: limits a rule to one hostname.
func ParseDomain(descriptor string) *Rule {
	kind, domain, found := strings.Cut(descriptor, ":")
	if !found {
		return &Rule{Type: Suffix, Payload: descriptor}
	}
	switch kind {
	case "domain":
		return &Rule{Type: Suffix, Payload: domain}
	case "full":
		return &Rule{Type: Full, Payload: domain}
	default:
		return nil
	}
}

func ParseFile(file string) (*Ruleset, error) {
	content, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}

	set := &Ruleset{}

	for _, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		if line == "" {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}

		descriptor := fields[0]
		var rule *Rule
		if strings.HasPrefix(descriptor, "include:") {
			rule = &Rule{Type: Include, Payload: descriptor[len("include:"):]}
		} else {
			rule = ParseDomain(descriptor)
		}
		if rule == nil {
			println("Unsupported rule: " + line)
			continue
		}

		var tags []string

		for i := 1; i < len(fields); i++ {
			if strings.HasPrefix(fields[i], "@") {
				tags = append(tags, fields[i][len("@"):])
			}
		}

		rule.Tags = tags

		set.Rules = append(set.Rules, rule)
	}

	return set, nil
}

func ParseDirectory(directory string) (map[string]*Ruleset, error) {
	files, err := os.ReadDir(directory)
	if err != nil {
		return nil, err
	}

	r := map[string]*Ruleset{}

	for _, file := range files {
		entry, err := ParseFile(path.Join(directory, file.Name()))
		if err != nil {
			return nil, err
		}

		r[file.Name()] = entry
	}

	return r, nil
}
