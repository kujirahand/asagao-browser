package lint

import "testing"

func TestCheckStructure(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []Finding
	}{
		{
			name:  "unclosed div and span",
			input: "<div><span>x",
			want: []Finding{
				{
					File:     "test.html",
					Severity: SeverityWarning,
					Code:     "html-unclosed",
					Message:  "unclosed element: <div> is never closed",
					Count:    1,
				},
				{
					File:     "test.html",
					Severity: SeverityWarning,
					Code:     "html-unclosed",
					Message:  "unclosed element: <span> is never closed",
					Count:    1,
				},
			},
		},
		{
			name:  "optional p end tag",
			input: "<p>hello",
		},
		{
			name:  "implicit li closing",
			input: "<ul><li>a<li>b</ul>",
		},
		{
			name:  "implicit table cell and row closing",
			input: "<table><tr><td>a<tr><td>b</table>",
		},
		{
			name:  "unclosed script",
			input: "<script>var x = 1;",
			want: []Finding{
				{
					File:     "test.html",
					Severity: SeverityWarning,
					Code:     "html-unclosed",
					Message:  "unclosed element: <script> is never closed",
					Count:    1,
				},
			},
		},
		{
			name:  "end tag closes p implicitly",
			input: "<div><p>text</div>",
		},
		{
			name:  "void elements",
			input: "<img><br><input>",
		},
		{
			name:  "implicit option closing",
			input: "<select><option>a<option>b</select>",
		},
		{
			name:  "obsolete void elements",
			input: "<basefont><bgsound><keygen><frame>",
		},
		{
			name:  "nested form start tag is ignored",
			input: "<form><form></form>",
		},
		{
			name:  "second button closes the first",
			input: "<button>a<button>b</button>",
		},
		{
			name:  "unmatched end tag",
			input: "</div>",
			want: []Finding{
				{
					File:     "test.html",
					Severity: SeverityWarning,
					Code:     "html-unmatched-end-tag",
					Message:  "end tag without a matching start tag: </div>",
					Count:    1,
				},
			},
		},
		{
			name:  "unmatched end tag within element",
			input: "<div></span></div>",
			want: []Finding{
				{
					File:     "test.html",
					Severity: SeverityWarning,
					Code:     "html-unmatched-end-tag",
					Message:  "end tag without a matching start tag: </span>",
					Count:    1,
				},
			},
		},
		{
			name:  "repeated unmatched end tag is aggregated",
			input: "</p></p>",
			want: []Finding{
				{
					File:     "test.html",
					Severity: SeverityWarning,
					Code:     "html-unmatched-end-tag",
					Message:  "end tag without a matching start tag: </p>",
					Count:    2,
				},
			},
		},
		{
			name:  "fragment document end tags are ignored",
			input: "</body></html>",
		},
		{
			name:  "implicitly closed nested element is not unmatched",
			input: "<div><span></div>",
		},
		{
			name:  "table fostered element",
			input: "<table><div>x</div></table>",
			want: []Finding{
				{
					File:     "test.html",
					Severity: SeverityWarning,
					Code:     "html-table-structure",
					Message:  "element <div> is not allowed directly inside <table>; the parser moves it out of the table",
					Count:    1,
				},
			},
		},
		{
			name:  "table fostered text",
			input: "<table>hello<tr><td>a</td></tr></table>",
			want: []Finding{
				{
					File:     "test.html",
					Severity: SeverityWarning,
					Code:     "html-table-structure",
					Message:  "text is not allowed directly inside <table>; the parser moves it out of the table",
					Count:    1,
				},
			},
		},
		{
			name:  "table cell outside row",
			input: "<table><td>a</td></table>",
			want: []Finding{
				{
					File:     "test.html",
					Severity: SeverityWarning,
					Code:     "html-table-structure",
					Message:  "table cell <td> is not inside a row (tr)",
					Count:    1,
				},
			},
		},
		{
			name:  "table cell contents are allowed",
			input: "<table><tr><td><div>x</div></td></tr></table>",
		},
		{
			name:  "table caption contents are allowed",
			input: "<table><caption><div>x</div></caption><tr><td>a</td></tr></table>",
		},
		{
			name:  "missing doctype in document",
			input: "<html><body>x</body></html>",
			want: []Finding{
				{
					File:     "test.html",
					Severity: SeverityWarning,
					Code:     "html-doctype",
					Message:  "the document has no doctype; without one, browsers use quirks mode",
					Count:    1,
				},
			},
		},
		{
			name:  "doctype omitted in fragment",
			input: "<p>x</p>",
		},
		{
			name:  "html doctype",
			input: "<!DOCTYPE html><html><body>x</body></html>",
		},
		{
			name:  "invalid doctype name",
			input: "<!DOCTYPE foo><html><body>x</body></html>",
			want: []Finding{
				{
					File:     "test.html",
					Severity: SeverityWarning,
					Code:     "html-doctype",
					Message:  `the doctype name is "foo", not "html"; browsers use quirks mode`,
					Count:    1,
				},
			},
		},
		{
			name:  "late doctype",
			input: "<html><!DOCTYPE html><body>x</body></html>",
			want: []Finding{
				{
					File:     "test.html",
					Severity: SeverityWarning,
					Code:     "html-doctype",
					Message:  "the doctype is not the first thing in the document and is ignored",
					Count:    1,
				},
			},
		},
		{
			name:  "aggregate repeated unclosed tag",
			input: "<div><div>",
			want: []Finding{
				{
					File:     "test.html",
					Severity: SeverityWarning,
					Code:     "html-unclosed",
					Message:  "unclosed element: <div> is never closed",
					Count:    2,
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := checkStructure("test.html", []byte(tt.input))

			if len(got) != len(tt.want) {
				t.Fatalf("checkStructure() returned %d findings; want %d: %#v", len(got), len(tt.want), got)
			}

			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("checkStructure()[%d] = %#v; want %#v", i, got[i], tt.want[i])
				}
			}
		})
	}
}
