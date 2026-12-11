//go:build asagao_js

package scripting

// runPageScript runs one page script inside the caller's job. Module
// scripts go through the ES module loader (module_loader_jswani.go).
func (s *jswaniSession) runPageScript(sc Script) error {
	if sc.module {
		return s.runModuleScript(sc)
	}
	_, err := s.vm.RunScript(sc.Name, sc.Source)
	return err
}
