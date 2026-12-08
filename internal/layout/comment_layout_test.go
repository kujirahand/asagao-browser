package layout

import "testing"

func sameTextPos(t *testing.T, with, without string) {
	t.Helper()
	a := textPos(run(t, with)[0])
	b := textPos(run(t, without)[0])
	if len(a) == 0 {
		t.Fatal("no text items")
	}
	if len(a) != len(b) {
		t.Fatalf("item count differs: %v vs %v", a, b)
	}
	for k, v := range b {
		if got, ok := a[k]; !ok || got != v {
			t.Errorf("text %q at %v with comments, %v without", k, got, v)
		}
	}
}

func TestCommentsBetweenBlocksDoNotAffectLayout(t *testing.T) {
	sameTextPos(t,
		`<body><!--$--><div>A</div><!--/$--> <!--x--><div>B</div><!--$!--></body>`,
		`<body><div>A</div> <div>B</div></body>`)
}

func TestCommentsBetweenFlexItemsDoNotAffectLayout(t *testing.T) {
	sameTextPos(t,
		`<body style="margin:0"><div style="display:flex;gap:10px;width:300px"><!--$--><div style="width:100px">A</div><!--/$--><div style="width:100px">B</div><!--x--></div></body>`,
		`<body style="margin:0"><div style="display:flex;gap:10px;width:300px"><div style="width:100px">A</div><div style="width:100px">B</div></div></body>`)
}
