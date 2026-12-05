package css

import "testing"

func TestLayerPriorityAndRollback(t *testing.T) {
	for _, tt := range []struct{ name, rules, inline, want string }{
		{"important reversal", "@layer a,b; @layer b {#x{color:blue!important}} @layer a {p{color:red!important}} #x{color:lime!important}", "", "red"},
		{"same-layer specificity", "@layer a {#x{color:red!important} p{color:blue!important}}", "", "red"},
		{"inline important", "@layer a {p{color:red!important}}", "color:blue!important", "blue"},
		{"normal rollback", "@layer a{p{color:red}} @layer b{p{color:blue;color:revert-layer}}", "", "red"},
		{"important rollback", "@layer a{p{color:red;color:revert-layer!important}} @layer b{p{color:blue!important}}", "", "blue"},
		{"important rollback range", "@layer a{p{color:red}} @layer b{p{color:revert-layer!important}} p{color:blue}", "", "red"},
		{"inline rollback", "@layer a{p{color:blue!important}}", "color:red;color:revert-layer!important", "blue"},
		{"unlayered rollback", "@layer a{p{color:red}} p{color:blue;color:revert-layer}", "", "red"},
		{"nested normal", "@layer a,b; @layer b{p{color:blue}} @layer a{ @layer inner{p{color:red}} }", "", "blue"},
		{"nested implicit layer", "@layer a{p{color:red} @layer inner{p{color:blue}}}", "", "red"},
		{"nested important", "@layer a,b; @layer b{p{color:red!important}} @layer a{p{color:red!important} @layer inner{p{color:blue!important}}}", "", "blue"},
		{"custom rollback", "@layer a{p{--x:red}} @layer b{p{--x:blue;--x:revert-layer}} p{color:var(--x)}", "", "red"},
		{"var rollback", "@layer a{p{color:red}} @layer b{p{color:blue;color:var(--missing,revert-layer)}}", "", "red"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := varStyle(t, "<style>"+tt.rules+"</style><p id='x' style='"+tt.inline+"'>x</p>")
			if s.Color != mustColor(t, tt.want) {
				t.Errorf("color = %v, want %s", s.Color, tt.want)
			}
		})
	}
}

func TestLayerRollbackShorthandAndSelection(t *testing.T) {
	s := varStyle(t, `<style>
	@layer a {
	  p { margin-left: 7px }
	  p::selection { color: red !important; background-color: lime }
	}
	@layer b {
	  p { margin: 11px; margin-left: revert-layer }
	  p::selection { color: blue !important; background-color: revert-layer }
	}
	</style><p>x</p>`)
	if s.Margin[3].Value != 7 || s.Margin[1].Value != 11 {
		t.Errorf("partial shorthand rollback: %+v", s.Margin)
	}
	if s.Selection.Foreground == nil || *s.Selection.Foreground != mustColor(t, "red") ||
		s.Selection.Background == nil || *s.Selection.Background != mustColor(t, "lime") {
		t.Errorf("selection foreground/background = %+v", s.Selection)
	}
}
