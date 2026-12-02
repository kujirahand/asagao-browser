package css

import "strings"

// Custom properties (--name) and var() substitution.
//
// A node's custom properties are resolved once, when its style is
// computed: the inherited (already resolved) values are overridden by
// the node's own declarations in cascade order, and every value is
// substituted against the node's full map. A name caught in a reference
// cycle, or whose substitution fails, becomes invalid and is dropped —
// it does not fall back to the inherited value. Substitution of var()
// in ordinary declarations that fails (undefined name without a
// fallback, or an invalid name) drops that declaration; CSS calls this
// "invalid at computed-value time" and would use the unset value, which
// this engine approximates by keeping the earlier declarations.

const (
	maxVarDepth  = 32
	maxVarLength = 64 << 10
)

// resolveCustoms computes a node's custom property map from its
// parent's resolved map and its own --* declarations in cascade order.
func resolveCustoms(inherited map[string]string, own []decl) map[string]string {
	if len(own) == 0 {
		return inherited
	}
	raw := make(map[string]string, len(inherited)+len(own))
	for k, v := range inherited {
		raw[k] = v
	}
	for _, d := range own {
		raw[d.prop] = d.val
	}
	resolved := make(map[string]string, len(raw))
	state := make(map[string]int, len(raw)) // 1 = resolving, 2 = done, 3 = invalid
	var resolve func(name string, depth int) (string, bool)
	resolve = func(name string, depth int) (string, bool) {
		switch state[name] {
		case 2:
			return resolved[name], true
		case 1, 3:
			return "", false
		}
		v, ok := raw[name]
		if !ok {
			return "", false
		}
		state[name] = 1
		out, ok := substituteVars(v, func(n string) (string, bool) {
			return resolve(n, depth+1)
		}, depth)
		if !ok {
			state[name] = 3
			return "", false
		}
		state[name] = 2
		resolved[name] = out
		return out, true
	}
	for name := range raw {
		resolve(name, 0)
	}
	return resolved
}

// substituteVars replaces every var() reference in val using lookup.
// It reports false when a reference has no value and no fallback, when
// the syntax is malformed, or when a size or depth limit is exceeded.
func substituteVars(val string, lookup func(name string) (string, bool), depth int) (string, bool) {
	if depth > maxVarDepth {
		return "", false
	}
	var sb strings.Builder
	for {
		i := indexVarFunc(val)
		if i < 0 {
			sb.WriteString(val)
			break
		}
		sb.WriteString(val[:i])
		rest := val[i+4:] // after "var("
		rest = strings.TrimLeft(rest, " \t\n\r")
		if !strings.HasPrefix(rest, "--") {
			return "", false
		}
		j := 0
		for j < len(rest) && !strings.ContainsRune(" \t\n\r,)", rune(rest[j])) {
			j++
		}
		name := rest[:j]
		rest = strings.TrimLeft(rest[j:], " \t\n\r")
		var fallback string
		hasFallback := false
		if strings.HasPrefix(rest, ",") {
			hasFallback = true
			rest = rest[1:]
			// The fallback runs to the matching close paren.
			d := 1
			k := 0
			for k < len(rest) {
				if rest[k] == '(' {
					d++
				} else if rest[k] == ')' {
					d--
					if d == 0 {
						break
					}
				}
				k++
			}
			if d != 0 {
				return "", false
			}
			fallback = strings.TrimSpace(rest[:k])
			rest = rest[k+1:]
		} else if strings.HasPrefix(rest, ")") {
			rest = rest[1:]
		} else {
			return "", false
		}
		if v, ok := lookup(name); ok {
			sb.WriteString(v)
		} else if hasFallback {
			fv, ok := substituteVars(fallback, lookup, depth+1)
			if !ok {
				return "", false
			}
			sb.WriteString(fv)
		} else {
			return "", false
		}
		if sb.Len() > maxVarLength {
			return "", false
		}
		val = rest
	}
	out := sb.String()
	if len(out) > maxVarLength {
		return "", false
	}
	return out, true
}

// indexVarFunc finds the next "var(" in s (the function name is ASCII
// case-insensitive), or -1.
func indexVarFunc(s string) int {
	for i := 0; i+4 <= len(s); i++ {
		if (s[i] == 'v' || s[i] == 'V') && strings.EqualFold(s[i:i+4], "var(") {
			return i
		}
	}
	return -1
}
