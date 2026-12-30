package rules

import (
	"fmt"
	"strings"
)

// Keep the original entries until every include filter has run. For example,
// apple.com must not prune advertising.apple.com before selecting @ads.
func (c catalog) resolver() func(string) ([]*entry, error) {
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
			if !seen[e] {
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
				if inc.matches(e) {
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

func Build(dirs ...string) (Lists, error) {
	c, err := load(dirs...)
	if err != nil {
		return nil, err
	}
	resolve := c.resolver()
	lists := Lists{}
	for name := range c {
		entries, err := resolve(name)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			lists.add(name, e.Rule)
			for _, tag := range e.tags {
				lists.add(name+"@"+tag, e.Rule)
			}
		}
	}
	// Empty selections do not produce a subscription.
	for _, s := range lists {
		s.compact()
	}
	return lists, nil
}
