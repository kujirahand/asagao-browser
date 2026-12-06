//go:build asagao_js

package scripting

import (
	"fmt"

	"github.com/evanw/esbuild/pkg/api"
)

func (s *sobekSession) runPageScript(sc Script) error {
	source := sc.Source
	if sc.module {
		// The empty export marks even dependency-free bundles as ESM.
		// esbuild removes it and preserves actual static imports and exports,
		// which sobek rejects before executing any of the script.
		result := api.Transform(source+"\nexport {};", api.TransformOptions{
			Sourcefile: sc.Name,
			Format:     api.FormatESModule,
			Supported:  map[string]bool{"dynamic-import": false},
		})
		if len(result.Errors) > 0 {
			return fmt.Errorf("module syntax: %s", api.FormatMessages(result.Errors, api.FormatMessagesOptions{Kind: api.ErrorMessage})[0])
		}
		// esbuild lowers dynamic import to an asynchronous require call. Keep
		// that binding private and reject the request without loading anything.
		source = `(function(require) { "use strict"; (function() {
` + string(result.Code) + `
})(); })(function() { throw new TypeError("Dynamic import is unsupported"); });`
	}
	_, err := s.vm.RunScript(sc.Name, source)
	return err
}
