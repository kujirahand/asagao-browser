package css

import "strings"

type cascadeOrigin uint8

const (
	cascadeUA cascadeOrigin = iota
	cascadeAuthor
	cascadeInline
)

type cascadeDecl struct {
	decl
	origin DeclOrigin
	kind   cascadeOrigin
	layer  int
}

func orderedMatches(matches []matched, important bool, emit func(matched)) {
	if !important {
		for _, m := range matches {
			emit(m)
		}
		return
	}
	// Reverse the layer groups, not the rules within each layer.
	for end := len(matches); end > 0; {
		start := end - 1
		for start > 0 && matches[start-1].layer == matches[end-1].layer {
			start--
		}
		for _, m := range matches[start:end] {
			emit(m)
		}
		end = start
	}
}

func cascadeBlock(out []cascadeDecl, ms []matched, kind cascadeOrigin, imp bool) []cascadeDecl {
	orderedMatches(ms, imp, func(m matched) {
		for _, d := range m.decls {
			if d.important == imp {
				out = append(out, cascadeDecl{d, DeclOrigin{Selector: m.selText, Sheet: m.sheet, Line: m.line, UA: m.ua}, kind, m.layer})
			}
		}
	})
	return out
}

func inlineBlock(out []cascadeDecl, ds []decl, imp bool) []cascadeDecl {
	for _, d := range ds {
		if d.important == imp {
			out = append(out, cascadeDecl{d, DeclOrigin{Inline: true}, cascadeInline, unlayeredRank})
		}
	}
	return out
}

func isLayerRollback(v string) bool {
	return strings.EqualFold(strings.TrimSpace(v), "revert-layer")
}

func rollsBack(prev, rollback cascadeDecl) bool {
	if prev.kind == rollback.kind {
		if rollback.kind != cascadeAuthor || prev.layer == rollback.layer {
			return true
		}
		// Important reverts declarations between the layer's normal
		// and important positions, including higher-ranked normal layers.
		return rollback.important && !prev.important && prev.layer > rollback.layer
	}
	return rollback.kind == cascadeAuthor && rollback.important && prev.kind == cascadeInline && !prev.important
}

// layerExclusions walks high to low to exclude only lower-priority
// declarations. Shorthand components are tracked separately.
func layerExclusions(ds []cascadeDecl, rollback func(int) bool) map[int]map[string]bool {
	var reverts map[string][]cascadeDecl
	var excluded map[int]map[string]bool
	for i := len(ds) - 1; i >= 0; i-- {
		d := ds[i]
		isRevert := rollback(i)
		if !isRevert && reverts == nil {
			continue
		}
		for _, prop := range expandProp(d.prop) {
			skip, rb := isRevert, isRevert
			for _, higher := range reverts[prop] {
				if rollsBack(d, higher) {
					skip = true
					rb = false
					break
				}
			}
			if skip {
				if excluded == nil {
					excluded = make(map[int]map[string]bool)
				}
				if excluded[i] == nil {
					excluded[i] = make(map[string]bool)
				}
				excluded[i][prop] = true
			}
			if rb {
				if reverts == nil {
					reverts = make(map[string][]cascadeDecl)
				}
				reverts[prop] = append(reverts[prop], d)
			}
		}
	}
	return excluded
}

func layerCustoms(ds []cascadeDecl) []decl {
	var custom []cascadeDecl
	for _, d := range ds {
		if strings.HasPrefix(d.prop, "--") {
			custom = append(custom, d)
		}
	}
	skip := layerExclusions(custom, func(i int) bool { return isLayerRollback(custom[i].val) })
	var out []decl
	for i, d := range custom {
		if !skip[i][d.prop] {
			out = append(out, d.decl)
		}
	}
	return out
}
