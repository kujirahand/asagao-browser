package css

import "strings"

// attr() and env() substitution, done in the cascade right after var().
//
// attr(name) is replaced by the element's attribute text and
// attr(name type) by the text followed by the unit when type is a unit
// (attr(data-w px)); "string", "number" and a missing type insert the text
// as is. attr(name, fallback) uses the fallback when the attribute is
// absent. env(name) knows the safe-area-inset-* and keyboard-inset-*
// names (always 0px: there are no screen insets in a document); an unknown
// name uses the fallback. A reference with neither a value nor a fallback
// makes the declaration invalid at computed-value time, like a failed
// var().

// indexFunc finds the next function token fn (written with its opening
// parenthesis, such as "attr(") in s, or -1. Matching is ASCII
// case-insensitive; text inside quoted strings and names glued to a
// preceding identifier character are not function tokens.
func indexFunc(s, fn string) int {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '"', '\'':
			i++
			for i < len(s) && s[i] != c {
				if s[i] == '\\' {
					i++
				}
				i++
			}
		default:
			if i+len(fn) <= len(s) && strings.EqualFold(s[i:i+len(fn)], fn) &&
				(i == 0 || !isIdentChar(s[i-1])) {
				return i
			}
		}
	}
	return -1
}

// hasAttrEnv reports whether v contains an attr() or env() call.
func hasAttrEnv(v string) bool {
	return indexFunc(v, "attr(") >= 0 || indexFunc(v, "env(") >= 0
}

var envNames = map[string]bool{
	"safe-area-inset-top": true, "safe-area-inset-right": true,
	"safe-area-inset-bottom": true, "safe-area-inset-left": true,
	"keyboard-inset-top": true, "keyboard-inset-right": true,
	"keyboard-inset-bottom": true, "keyboard-inset-left": true,
}

// attrUnits are the attr() type keywords that append a unit.
var attrUnits = map[string]bool{
	"%": true, "px": true, "em": true, "rem": true, "pt": true, "pc": true,
	"mm": true, "cm": true, "in": true, "ch": true, "ex": true,
	"vw": true, "vh": true, "vmin": true, "vmax": true,
}

// substituteAttrEnv replaces every attr() and env() call in val. attr
// reports the attribute value of the element being styled.
func substituteAttrEnv(val string, attr func(name string) (string, bool), depth int) (string, bool) {
	return substituteAttrEnvMode(val, attr, depth, false)
}

func substituteAttrEnvMode(val string, attr func(name string) (string, bool), depth int, content bool) (string, bool) {
	if depth > maxVarDepth {
		return "", false
	}
	var sb strings.Builder
	for {
		ia, ie := indexFunc(val, "attr("), indexFunc(val, "env(")
		i, fn := ia, "attr("
		if ia < 0 || (ie >= 0 && ie < ia) {
			i, fn = ie, "env("
		}
		if i < 0 {
			sb.WriteString(val)
			break
		}
		sb.WriteString(val[:i])
		end := matchClose(val, i+len(fn)-1, '(', ')')
		if end < 0 {
			return "", false
		}
		parts := splitTopLevel(val[i+len(fn):end], ',')
		first := strings.Fields(parts[0])
		fallback, hasFallback := "", len(parts) > 1
		if hasFallback {
			fallback = strings.TrimSpace(strings.Join(parts[1:], ","))
		}
		if len(first) == 0 {
			return "", false
		}
		res, found := "", false
		if fn == "attr(" && content {
			if len(first) > 2 || len(first) == 2 && !strings.EqualFold(first[1], "raw-string") && !strings.EqualFold(first[1], "string") {
				return "", false
			}
			if v, ok := attr(strings.ToLower(first[0])); ok || !hasFallback {
				res, found = quoteContentAttr(v), true
			}
		} else if fn == "attr(" {
			if v, ok := attr(strings.ToLower(first[0])); ok {
				res, found = v, true
				if len(first) > 1 {
					if t := strings.ToLower(first[1]); attrUnits[t] {
						// A typed attr() needs a bare number; anything else
						// fails the conversion and uses the fallback.
						if l, isNum := ParseLength(strings.TrimSpace(v)); isNum && l.Unit == UnitNone && l.Calc == nil {
							res = strings.TrimSpace(v) + t
						} else {
							res, found = "", false
						}
					}
				}
			}
		} else if envNames[strings.ToLower(first[0])] {
			res, found = "0px", true
		}
		if !found {
			if !hasFallback {
				return "", false
			}
			fv, ok := substituteAttrEnvMode(fallback, attr, depth+1, content)
			if !ok {
				return "", false
			}
			res = fv
		}
		sb.WriteString(res)
		if sb.Len() > maxVarLength {
			return "", false
		}
		val = val[end+1:]
	}
	return sb.String(), true
}
