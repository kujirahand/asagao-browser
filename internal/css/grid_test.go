package css

import "testing"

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
