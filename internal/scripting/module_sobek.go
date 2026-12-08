//go:build asagao_js

package scripting

// runPageScript runs one page script inside the caller's job. Module
// scripts go through the ES module loader (module_loader_sobek.go).
func (s *sobekSession) runPageScript(sc Script) error {
	if sc.module {
		return s.runModuleScript(sc)
	}
	_, err := s.vm.RunScript(sc.Name, measure569CPatchSource(sc.Name, measure569PatchFlightSource(sc.Name, measure569PatchSource(sc.Name, measureMPPatchSource(sc.Name, sc.Source)))))
	if isAsyncGeneratorError(err) {
		// Issue #396: Sobek cannot compile async generators, and
		// the compile error kills the whole script. Rewrite the
		// definitions as empty async iterators and retry once. If
		// the retry also fails, the original error stands (the
		// caller logs it and the next script still runs).
		if rw := rewriteAsyncGenerators(sc.Source); rw.Count > 0 {
			if _, rerr := s.vm.RunScript(sc.Name, rw.Source); rerr == nil {
				return nil
			}
		}
	}
	return err
}
