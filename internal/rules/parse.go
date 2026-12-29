package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type Kind string

const (
	Full    Kind = "full"
	Suffix  Kind = "domain"
	Keyword Kind = "keyword"
	Regex   Kind = "regexp"
	IPv4    Kind = "ipv4"
	IPv6    Kind = "ipv6"
)

type Rule struct {
	Kind  Kind
	Value string
}

type entry struct {
	Rule
	tags []string
}

type inclusion struct {
	name    string
	filters []string
}

type list struct {
	entries  []*entry
	includes []inclusion
}

type catalog map[string]*list

var (
	validName    = regexp.MustCompile(`^[a-z0-9!-]+$`)
	validTag     = regexp.MustCompile(`^[a-z0-9!]+$`)
	validLabel   = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	validKeyword = regexp.MustCompile(`^[a-z0-9.-]+$`)
)

func ParseDomain(s string) (Rule, error) {
	typ, value, explicit := strings.Cut(s, ":")
	if !explicit {
		typ, value = string(Suffix), s
	}
	if value == "" {
		return Rule{}, fmt.Errorf("empty rule %q", s)
	}
	if Kind(typ) != Regex {
		value = strings.ToLower(value)
	}
	switch Kind(typ) {
	case Suffix, Full:
		if len(value) > 253 {
			return Rule{}, fmt.Errorf("domain too long: %q", value)
		}
		for _, label := range strings.Split(value, ".") {
			if !validLabel.MatchString(label) {
				return Rule{}, fmt.Errorf("bad domain %q", value)
			}
		}
	case Keyword:
		if !validKeyword.MatchString(value) {
			return Rule{}, fmt.Errorf("bad keyword %q", value)
		}
	case Regex:
		if _, err := regexp.Compile(value); err != nil {
			return Rule{}, err
		}
	default:
		return Rule{}, fmt.Errorf("unknown rule type %q", typ)
	}
	return Rule{Kind(typ), value}, nil
}

func (c catalog) get(name string) *list {
	if c[name] == nil {
		c[name] = &list{}
	}
	return c[name]
}

func (c catalog) parse(name, line string) error {
	text, _, _ := strings.Cut(line, "#")
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return nil
	}
	target, include := strings.CutPrefix(fields[0], "include:")
	var tags, affiliations []string
	for _, f := range fields[1:] {
		s := strings.ToLower(f[1:])
		if f[0] == '&' && !include && validName.MatchString(s) {
			affiliations = append(affiliations, s)
			continue
		}
		attr := s
		if include {
			attr = strings.TrimPrefix(s, "-")
		}
		if f[0] != '@' || !validTag.MatchString(attr) {
			return fmt.Errorf("bad attribute %q", f)
		}
		tags = append(tags, s)
	}
	l := c.get(name)
	if include {
		target = strings.ToLower(target)
		if !validName.MatchString(target) {
			return fmt.Errorf("bad include %q", target)
		}
		l.includes = append(l.includes, inclusion{target, tags})
		return nil
	}
	r, err := ParseDomain(fields[0])
	if err != nil {
		return err
	}
	e := &entry{r, tags}
	l.entries = append(l.entries, e)
	for _, aff := range affiliations {
		dest := c.get(aff)
		dest.entries = append(dest.entries, e)
	}
	return nil
}

func load(dirs ...string) (catalog, error) {
	c := catalog{}
	for _, dir := range dirs {
		files, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			name := f.Name()
			if !validName.MatchString(name) || !f.Type().IsRegular() {
				return nil, fmt.Errorf("unexpected source %s", name)
			}
			path := filepath.Join(dir, name)
			data, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			c.get(name)
			for i, line := range strings.Split(string(data), "\n") {
				if err := c.parse(name, line); err != nil {
					return nil, fmt.Errorf("%s:%d: %w", path, i+1, err)
				}
			}
		}
	}
	return c, nil
}

func (inc inclusion) matches(e *entry, restoreTag string) bool {
	for _, t := range inc.filters {
		if restoreTag != "" && t == "-"+restoreTag {
			continue
		}
		tag, exclude := strings.CutPrefix(t, "-")
		if slices.Contains(e.tags, tag) == exclude {
			return false
		}
	}
	return true
}
