package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #389: integer repeat() expands at parse time.
func TestParseGridTracksRepeat(t *testing.T) {
	t.Run("fr copies", func(t *testing.T) {
		tracks := parseGridTracks("repeat(4, 1fr)")
		if len(tracks) != 4 {
			t.Fatalf("got %d tracks, want 4", len(tracks))
		}
		for _, tr := range tracks {
			if !tr.Flex {
				t.Errorf("track %+v, want flex", tr)
			}
		}
	})
	t.Run("multi-track body with nested comma", func(t *testing.T) {
		tracks := parseGridTracks("repeat(2, 50px minmax(0, 1fr))")
		if len(tracks) != 4 {
			t.Fatalf("got %d tracks, want 4", len(tracks))
		}
		if tracks[0].Size.Value != 50 || !tracks[1].Flex || tracks[2].Size.Value != 50 || !tracks[3].Flex {
			t.Errorf("tracks = %+v, want [50px flex 50px flex]", tracks)
		}
	})
	t.Run("mixed with surrounding tracks", func(t *testing.T) {
		tracks := parseGridTracks("100px repeat(2, 1fr) auto")
		if len(tracks) != 4 || tracks[0].Size.Value != 100 || !tracks[1].Flex || !tracks[2].Flex || !tracks[3].Auto {
			t.Errorf("tracks = %+v, want [100px flex flex auto]", tracks)
		}
	})
	t.Run("case and whitespace", func(t *testing.T) {
		if tracks := parseGridTracks("REPEAT( 3 ,  1FR )"); len(tracks) != 3 {
			t.Errorf("got %d tracks, want 3", len(tracks))
		}
	})
	t.Run("cap counts expanded tracks", func(t *testing.T) {
		if tracks := parseGridTracks("repeat(32, 1fr)"); len(tracks) != 32 {
			t.Errorf("repeat(32) got %d tracks, want 32", len(tracks))
		}
		if tracks := parseGridTracks("repeat(33, 1fr)"); tracks != nil {
			t.Errorf("repeat(33) = %v, want nil", tracks)
		}
	})
	for _, bad := range []string{
		"repeat(0, 1fr)",
		"repeat(-1, 1fr)",
		"repeat(2.5, 1fr)",
		"repeat(2, repeat(2, 1fr))", // nested
		"repeat(auto-fill, 1fr)",    // the auto forms are not this parser's job
		"repeat(auto-fit, minmax(0, 1fr))",
		"repeat(2, 1fr, 2fr)", // second top-level comma
		"repeat(2, minmax(0, 1fr)", // unbalanced
		"repeat(2)",           // no body
		"repeat(, 1fr)",       // no count
	} {
		t.Run("invalid: "+bad, func(t *testing.T) {
			if tracks := parseGridTracks(bad); tracks != nil {
				t.Errorf("parseGridTracks(%q) = %v, want nil", bad, tracks)
			}
		})
	}
}

// Issue #438: fr tracks take any nonnegative <number> factor, not just 1fr.
func TestGridTemplateColumnsFlexFactors(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<style>div{display:grid;grid-template-columns:2fr 5fr}</style><div>a</div>`))
	if err != nil {
		t.Fatal(err)
	}
	divs := findAll(doc.Body, "div")
	if len(divs) != 1 {
		t.Fatalf("found %d div, want 1", len(divs))
	}
	st := ComputeStyles(doc, doc.StylesheetText).Style(divs[0])
	if st.NamedGrid == nil || len(st.NamedGrid.Columns) != 2 {
		t.Fatalf("NamedGrid = %+v, want two tracks", st.NamedGrid)
	}
	for i, want := range []float64{2, 5} {
		if tr := st.NamedGrid.Columns[i]; !tr.Flex || tr.FlexFactor != want {
			t.Errorf("track %d = %+v, want flex factor %v", i, tr, want)
		}
	}

	for _, tc := range []struct {
		in      string
		factors []float64
	}{
		{"0.5fr", []float64{0.5}},
		{"0fr", []float64{0}},
		{"minmax(100px, 2fr)", []float64{2}},
		{"repeat(2, 1fr 2fr)", []float64{1, 2, 1, 2}},
	} {
		tracks := parseGridTracks(tc.in)
		if len(tracks) != len(tc.factors) {
			t.Errorf("parseGridTracks(%q) = %+v, want %d tracks", tc.in, tracks, len(tc.factors))
			continue
		}
		for i, want := range tc.factors {
			if !tracks[i].Flex || tracks[i].FlexFactor != want {
				t.Errorf("parseGridTracks(%q)[%d] = %+v, want flex factor %v", tc.in, i, tracks[i], want)
			}
		}
	}
	if tracks := parseGridTracks("minmax(100px, 2fr)"); len(tracks) == 1 && tracks[0].Size.Value != 100 {
		t.Errorf("minmax(100px, 2fr) min = %+v, want 100px", tracks[0].Size)
	}
	// minmax(0, auto) has long shared the free space like a 1fr
	// track in this engine; it keeps factor 1 next to real fr tracks.
	if tracks := parseGridTracks("minmax(0, auto)"); len(tracks) != 1 ||
		!tracks[0].Flex || tracks[0].FlexFactor != 1 {
		t.Errorf("minmax(0, auto) = %+v, want flex factor 1", tracks)
	}

	for _, bad := range []string{"-1fr", "2fx", "fr", "minmax(1fr, 2fr)"} {
		if tracks := parseGridTracks(bad); len(tracks) != 0 {
			t.Errorf("parseGridTracks(%q) = %+v, want no tracks", bad, tracks)
		}
	}
}
