package rules

import "fmt"

// For positive-only subscription formats a suffix cannot exclude one host.
// Publish the exceptions separately and also merge them into the broad lists.
// The client must load the exception lists before the two broad lists.
func (lists Lists) regions() error {
	cn, foreign := lists["cn"], lists["geolocation-!cn"]
	if cn == nil || foreign == nil {
		return nil
	}
	direct, proxy := lists["geolocation-!cn@cn"], lists["cn@!cn"]
	for r := range direct {
		if proxy[r] {
			return fmt.Errorf("both @cn and @!cn for %s", r.Value)
		}
		cn[r] = true
		delete(foreign, r)
	}
	for r := range proxy {
		foreign[r] = true
		delete(cn, r)
	}
	// Explicit regional exceptions take precedence over untagged entries.
	for r := range cn {
		if !direct[r] && proxy.covers(r) {
			delete(cn, r)
		}
	}
	for r := range foreign {
		if direct.covers(r) {
			if proxy[r] {
				return fmt.Errorf("conflicting explicit exception under @cn: %s", r.Value)
			}
			delete(foreign, r)
		} else if cn[r] {
			delete(foreign, r)
		}
	}
	// Record nested exceptions before compacting either side. This protects
	// specific hosts even when the same side also includes a much broader suffix.
	for r := range cn {
		if foreign.covers(r) {
			lists.add("geolocation-!cn@cn", r)
		}
	}
	for r := range foreign {
		if cn.covers(r) {
			lists.add("cn@!cn", r)
		}
	}
	// A later list cannot override an earlier subscription. Fail rather than
	// publishing a newly ambiguous hierarchy with an unknown routing outcome.
	for r := range foreign {
		if lists["geolocation-!cn@cn"].covers(r) {
			return fmt.Errorf("unreachable proxy rule %s", r.Value)
		}
	}
	return nil
}
