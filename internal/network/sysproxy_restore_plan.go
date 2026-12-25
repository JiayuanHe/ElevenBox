package network

type proxyKindState struct {
	Enabled    bool
	Host, Port string
}

type ownedRestorePlan struct {
	Service       string
	HTTP          *proxyKindState
	HTTPS         *proxyKindState
	SOCKS         *proxyKindState
	Bypass        []string
	RestoreBypass bool
}

func proxyOwnedByElevenBox(current proxyKindState, host, port string) bool {
	return current.Enabled && current.Host == host && current.Port == port
}

func planOwnedRestore(service string, before, current map[string]proxyKindState, beforeBypass, currentBypass []string, currentBypassOK bool, host, port string, elevenBypass []string) ownedRestorePlan {
	plan := ownedRestorePlan{Service: service}
	ownedAny := false
	if cur, ok := current["webproxy"]; ok && proxyOwnedByElevenBox(cur, host, port) {
		entry := before["webproxy"]
		plan.HTTP = &entry
		ownedAny = true
	}
	if cur, ok := current["securewebproxy"]; ok && proxyOwnedByElevenBox(cur, host, port) {
		entry := before["securewebproxy"]
		plan.HTTPS = &entry
		ownedAny = true
	}
	if cur, ok := current["socksfirewallproxy"]; ok && proxyOwnedByElevenBox(cur, host, port) {
		entry := before["socksfirewallproxy"]
		plan.SOCKS = &entry
		ownedAny = true
	}
	if ownedAny && currentBypassOK && sameBypassStrings(currentBypass, elevenBypass) {
		plan.RestoreBypass = true
		plan.Bypass = append([]string(nil), beforeBypass...)
	}
	return plan
}

func (p ownedRestorePlan) empty() bool {
	return p.HTTP == nil && p.HTTPS == nil && p.SOCKS == nil && !p.RestoreBypass
}

func sameBypassStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	left := append([]string(nil), a...)
	right := append([]string(nil), b...)
	sortStrings(left)
	sortStrings(right)
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func sortStrings(values []string) {
	for i := 0; i < len(values); i++ {
		for j := i + 1; j < len(values); j++ {
			if values[j] < values[i] {
				values[i], values[j] = values[j], values[i]
			}
		}
	}
}
