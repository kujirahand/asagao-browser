package css

import "strings"

// Custom properties (--name) and var() substitution.
//
// A node's custom properties are resolved once, when its style is
// computed: the inherited (already resolved) values are overridden by
// the node's own declarations in cascade order, and every value is
// substituted against the node's full map. A name caught in a reference
// cycle, or whose substitution fails, becomes invalid and is dropped —
// it does not fall back to the inherited value. Cycle detection uses
// the dependency graph of var() references (references inside
// fallbacks count, as the spec requires), so a fallback cannot rescue
// a name that takes part in a cycle. A var() substitution in an
// ordinary declaration that fails makes that declaration "invalid at
// computed-value time": the property takes its unset value (inherited
// or initial), which the cascade applies in cascade.go.

const (
	maxVarDepth  = 32
	maxVarLength = 64 << 10
)

// resolveCustoms computes a node's custom property map from its
// parent's resolved map and its own --* declarations in cascade order.
func resolveCustoms(inherited map[string]string, own []decl) map[string]string {
	return resolveCustomsReg(inherited, own, nil)
}

// resolveCustomsReg is resolveCustoms with @property registrations: a var()
// that names an unset custom property without a fallback takes the
// registered initial-value.
func resolveCustomsReg(inherited map[string]string, own []decl, props map[string]propRegistration) map[string]string {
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
	// Names taking part in a reference cycle are invalid before any
	// substitution runs, so a fallback inside the cycle cannot rescue
	// one of them.
	for name := range cycleMembers(own) {
		state[name] = 3
	}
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
			if reg, found := props[name]; found && reg.HasInitial {
				return reg.Initial, true
			}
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

// cycleMembers returns the node's own custom property names that take
// part in a var() reference cycle. The dependency graph includes
// references inside fallbacks; only own names can cycle, since
// inherited values are already fully substituted.
func cycleMembers(own []decl) map[string]bool {
	raw := make(map[string]string, len(own))
	for _, d := range own {
		raw[d.prop] = d.val
	}
	deps := make(map[string][]string, len(raw))
	for name, v := range raw {
		seen := map[string]bool{}
		for rest := v; ; {
			i := indexVarFunc(rest)
			if i < 0 {
				break
			}
			rest = rest[i+4:]
			rest = strings.TrimLeft(rest, " \t\n\r")
			j := 0
			for j < len(rest) && !strings.ContainsRune(" \t\n\r,)", rune(rest[j])) {
				j++
			}
			if j > 0 {
				if nm := rest[:j]; strings.HasPrefix(nm, "--") && !seen[nm] {
					seen[nm] = true
					if _, ok := raw[nm]; ok {
						deps[name] = append(deps[name], nm)
					}
				}
			}
			rest = rest[j:]
		}
	}
	out := map[string]bool{}
	for name := range raw {
		// A name is in a cycle when it can reach itself.
		stack := append([]string(nil), deps[name]...)
		visited := map[string]bool{}
		for len(stack) > 0 {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if n == name {
				out[name] = true
				break
			}
			if visited[n] {
				continue
			}
			visited[n] = true
			stack = append(stack, deps[n]...)
		}
	}
	return out
}

// indexVarFunc finds the next var() function token in s, or -1. The
// function name is ASCII case-insensitive; occurrences inside quoted
// strings and ones glued to a preceding identifier character (as in
// "avar(" or "--var(") are not function tokens.
func indexVarFunc(s string) int {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"', '\'':
			// Skip a quoted string.
			q := s[i]
			i++
			for i < len(s) && s[i] != q {
				if s[i] == '\\' {
					i++
				}
				i++
			}
		case 'v', 'V':
			if i+4 <= len(s) && strings.EqualFold(s[i:i+4], "var(") &&
				(i == 0 || !isIdentChar(s[i-1])) {
				return i
			}
		}
	}
	return -1
}

func isIdentChar(c byte) bool {
	return c == '-' || c == '_' ||
		('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9') ||
		c >= 0x80
}
