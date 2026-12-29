package rules

import (
	"fmt"
	"slices"
	"strings"
)

// Keep the original entries until every include filter has run. For example,
// apple.com must not prune advertising.apple.com before selecting @ads.
// legacyTag selects a compatibility view only for the historical URLs below.
func (c catalog) resolver(legacyTag string) func(string) ([]*entry, error) {
	cache := make(map[string][]*entry)
	visiting := map[string]bool{}
	var visit func(string) ([]*entry, error)
	visit = func(name string) ([]*entry, error) {
		if out, ok := cache[name]; ok {
			return out, nil
		}
		if visiting[name] {
			return nil, fmt.Errorf("include cycle at %s", name)
		}
		l := c[name]
		if l == nil {
			return nil, fmt.Errorf("missing list %s", name)
		}
		visiting[name] = true
		seen := map[*entry]bool{}
		var out []*entry
		add := func(e *entry) {
			if !seen[e] && (legacyTag == "" || slices.Contains(e.tags, legacyTag)) {
				seen[e] = true
				out = append(out, e)
			}
		}
		for _, e := range l.entries {
			add(e)
		}
		for _, inc := range l.includes {
			child, err := visit(inc.name)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			for _, e := range child {
				// Restore excluded !cn entries without bypassing other filters.
				// Legacy cn candidates are intersected with the actual category later.
				if legacyTag == "cn" || inc.matches(e, legacyTag) {
					add(e)
				}
			}
		}
		delete(visiting, name)
		cache[name] = out
		return out, nil
	}
	return visit
}

type Set map[Rule]bool
type Lists map[string]Set

func (lists Lists) add(name string, r Rule) {
	if lists[name] == nil {
		lists[name] = Set{}
	}
	lists[name][r] = true
}

// A suffix covers itself and subdomains only at label boundaries.
func (s Set) covers(r Rule) bool {
	return s[r] || s.hasParent(r)
}

func (s Set) hasParent(r Rule) bool {
	v := r.Value
	switch r.Kind {
	case Suffix:
		_, v, _ = strings.Cut(v, ".")
	case Full:
		// A suffix at the same name covers an exact host.
	default:
		return false
	}
	for v != "" {
		if s[Rule{Suffix, v}] {
			return true
		}
		_, v, _ = strings.Cut(v, ".")
	}
	return false
}

func (s Set) compact() {
	for r := range s {
		if s.hasParent(r) {
			delete(s, r)
		}
	}
}

func intersection(a, b Set) Set {
	out := Set{}
	for r := range a {
		if b.covers(r) {
			out[r] = true
		}
	}
	for r := range b {
		if a.covers(r) {
			out[r] = true
		}
	}
	return out
}

// These historical URLs represent exceptions removed by upstream's negative
// filters. Rebuild them from source without putting them back in their parent.
var exceptionLists = []string{
	"category-bank-cn", "category-dev-cn", "category-electronic-cn", "category-entertainment-cn",
	"category-games-cn", "category-games", "category-social-media-cn", "cn", "geolocation-cn",
}

func (c catalog) compatibility(lists Lists) error {
	for tag, names := range map[string][]string{
		"!cn": exceptionLists,
		"cn":  {"category-ads", "category-ads-all", "category-cn-expat"},
	} {
		resolve := c.resolver(tag)
		for _, name := range names {
			key := name + "@" + tag
			if c[name] == nil || (tag == "cn" && len(lists[key]) > 0) {
				continue
			}
			entries, err := resolve(name)
			if err != nil {
				return err
			}
			candidates := Set{}
			for _, e := range entries {
				candidates[e.Rule] = true
			}
			if tag == "cn" {
				candidates = intersection(lists[name], candidates)
			}
			if len(candidates) > 0 {
				lists[key] = candidates
			}
		}
	}
	// V2Fly now publishes the @!cn exceptions separately from geolocation-cn.
	for r := range lists["category-cn-expat"] {
		lists.add("cn@!cn", r)
		lists.add("geolocation-cn@!cn", r)
	}
	return nil
}

func Build(dirs ...string) (Lists, error) {
	c, err := load(dirs...)
	if err != nil {
		return nil, err
	}
	resolve := c.resolver("")
	lists := Lists{}
	for name := range c {
		entries, err := resolve(name)
		if err != nil {
			return nil, err
		}
		if len(entries) == 0 {
			return nil, fmt.Errorf("empty list %s", name)
		}
		for _, e := range entries {
			lists.add(name, e.Rule)
			for _, tag := range e.tags {
				lists.add(name+"@"+tag, e.Rule)
			}
		}
	}
	if err := c.compatibility(lists); err != nil {
		return nil, err
	}
	if err := lists.regions(); err != nil {
		return nil, err
	}
	for name, s := range lists {
		s.compact()
		if len(s) == 0 {
			return nil, fmt.Errorf("empty list %s", name)
		}
	}
	return lists, nil
}
