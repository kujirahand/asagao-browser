package loadprofile

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestAddExclusiveAndEntries(t *testing.T) {
	r := New()
	r.AddExclusive(PhaseLayout, 3*time.Millisecond)
	r.AddExclusive(PhaseFetch, 5*time.Millisecond)
	r.AddExclusive(PhaseParse, 5*time.Millisecond)
	r.AddExclusive(PhaseLayout, 2*time.Millisecond)

	if got, want := r.Exclusive(PhaseLayout), 5*time.Millisecond; got != want {
		t.Fatalf("Exclusive(layout) = %v, want %v", got, want)
	}
	entries := r.Entries()
	if len(entries) != 3 {
		t.Fatalf("len(Entries()) = %d, want 3", len(entries))
	}
	// All three total 5ms, so the tie is broken by phase name.
	for i, want := range []Phase{PhaseFetch, PhaseLayout, PhaseParse} {
		if got := entries[i].Phase; got != want {
			t.Fatalf("Entries()[%d].Phase = %q, want %q", i, got, want)
		}
	}
}

func TestEntriesSortsByDurationDescending(t *testing.T) {
	r := New()
	r.AddExclusive(PhaseParse, 1*time.Millisecond)
	r.AddExclusive(PhaseLayout, 9*time.Millisecond)
	r.AddExclusive(PhaseFetch, 4*time.Millisecond)
	entries := r.Entries()
	for i, want := range []Phase{PhaseLayout, PhaseFetch, PhaseParse} {
		if got := entries[i].Phase; got != want {
			t.Fatalf("Entries()[%d].Phase = %q, want %q", i, got, want)
		}
	}
}

func TestAddSubIsSeparate(t *testing.T) {
	r := New()
	r.AddExclusive(PhaseLayout, 10*time.Millisecond)
	r.AddSub(PhaseText, 3*time.Millisecond)
	r.AddSub(PhaseText, 2*time.Millisecond)

	if got, want := r.SubTotal(PhaseText), 5*time.Millisecond; got != want {
		t.Fatalf("SubTotal(text) = %v, want %v", got, want)
	}
	if got := r.Exclusive(PhaseText); got != 0 {
		t.Fatalf("Exclusive(text) = %v, want 0", got)
	}
	if got, want := r.Exclusive(PhaseLayout), 10*time.Millisecond; got != want {
		t.Fatalf("Exclusive(layout) = %v, want %v", got, want)
	}
	// Sub phases must not appear among the exclusive entries.
	for _, e := range r.Entries() {
		if e.Phase == PhaseText || e.Phase == PhaseImage {
			t.Fatalf("sub phase %q appeared in Entries()", e.Phase)
		}
	}
}

func TestNilRecorder(t *testing.T) {
	var r *Recorder
	r.AddExclusive(PhaseFetch, time.Millisecond)
	r.AddSub(PhaseText, time.Millisecond)
	ran := false
	r.TimeExclusive(PhaseFetch, func() { ran = true })
	r.TimeSub(PhaseText, func() {})
	if !ran {
		t.Fatal("TimeExclusive on a nil recorder did not run fn")
	}
	if got := r.Exclusive(PhaseFetch); got != 0 {
		t.Fatalf("nil Exclusive(fetch) = %v, want 0", got)
	}
	if got := r.SubTotal(PhaseText); got != 0 {
		t.Fatalf("nil SubTotal(text) = %v, want 0", got)
	}
	if entries := r.Entries(); entries != nil {
		t.Fatalf("nil Entries() = %v, want nil", entries)
	}
	var buf bytes.Buffer
	r.Report(&buf, time.Second) // must not panic or write
	if buf.Len() != 0 {
		t.Fatalf("nil Report wrote %q", buf.String())
	}
}

func TestNegativeDurationIsClamped(t *testing.T) {
	r := New()
	r.AddExclusive(PhaseFetch, -time.Millisecond)
	r.AddSub(PhaseText, -time.Millisecond)
	if got := r.Exclusive(PhaseFetch); got != 0 {
		t.Fatalf("Exclusive(fetch) = %v, want 0", got)
	}
	if got := r.SubTotal(PhaseText); got != 0 {
		t.Fatalf("SubTotal(text) = %v, want 0", got)
	}
}

func TestReport(t *testing.T) {
	r := New()
	r.AddExclusive(PhaseFetch, 45*time.Millisecond)
	r.AddExclusive(PhaseParse, 10*time.Millisecond)
	r.AddExclusive(PhaseCSS, 8*time.Millisecond)
	r.AddExclusive(PhaseScript, 7*time.Millisecond)
	r.AddExclusive(PhaseLayout, 20*time.Millisecond)
	r.AddExclusive(PhasePaint, 5*time.Millisecond)
	r.AddSub(PhaseText, 12*time.Millisecond)
	r.AddSub(PhaseImage, 4*time.Millisecond)
	r.AddSub(PhaseSettle, 3*time.Millisecond)

	var buf bytes.Buffer
	r.Report(&buf, 123*time.Millisecond)
	got := buf.String()
	for _, want := range []string{
		"load-breakdown total=123ms",
		"取得 (fetch): 45ms",
		"HTMLパース (parse): 10ms",
		"CSS (css): 8ms",
		"JS実行 (script): 7ms",
		"レイアウト (layout): 20ms",
		"描画 (paint): 5ms",
		"うち テキスト計測 (text): 12ms",
		"うち 画像デコード (image): 4ms",
		"うち 静穏待ち (settle): 3ms",
		// other = 123 - (45+10+8+7+20+5) = 28ms
		"その他 (other): 28ms (22.8%)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Report() missing %q:\n%s", want, got)
		}
	}
	// The largest exclusive phase comes first.
	if i := strings.Index(got, "取得 (fetch)"); i < 0 {
		t.Fatalf("no fetch line:\n%s", got)
	} else if j := strings.Index(got, "レイアウト (layout)"); j >= 0 && j < i {
		t.Errorf("layout line precedes fetch line:\n%s", got)
	}
}

func TestReportOtherClampsAtZero(t *testing.T) {
	r := New()
	r.AddExclusive(PhaseFetch, 200*time.Millisecond)
	var buf bytes.Buffer
	r.Report(&buf, 100*time.Millisecond)
	if !strings.Contains(buf.String(), "その他 (other): 0s (0.0%)") {
		t.Fatalf("Report() = %q, want other clamped to 0", buf.String())
	}
}

func TestActive(t *testing.T) {
	SetActive(nil)
	t.Cleanup(func() { SetActive(nil) })

	r := New()
	SetActive(r)
	if got := Active(); got != r {
		t.Fatalf("Active() = %p, want %p", got, r)
	}
	AddSub(PhaseText, 2*time.Millisecond)
	if got, want := r.SubTotal(PhaseText), 2*time.Millisecond; got != want {
		t.Fatalf("SubTotal(text) = %v, want %v", got, want)
	}
	SetActive(nil)
	AddSub(PhaseText, 3*time.Millisecond)
	if got, want := r.SubTotal(PhaseText), 2*time.Millisecond; got != want {
		t.Fatalf("SubTotal(text) after clear = %v, want %v", got, want)
	}
}

func TestTimeMethods(t *testing.T) {
	r := New()
	// The elapsed time must be measured when fn returns, not when the
	// timer is registered: a fn that sleeps must show up in the totals.
	r.TimeExclusive(PhaseFetch, func() { time.Sleep(3 * time.Millisecond) })
	r.TimeSub(PhaseText, func() { time.Sleep(3 * time.Millisecond) })
	if got := r.Exclusive(PhaseFetch); got < 2*time.Millisecond {
		t.Fatalf("Exclusive(fetch) = %v, want >= 2ms", got)
	}
	if got := r.SubTotal(PhaseText); got < 2*time.Millisecond {
		t.Fatalf("SubTotal(text) = %v, want >= 2ms", got)
	}
}

func TestCounters(t *testing.T) {
	r := New()
	r.AddCount("b", 2)
	r.AddCount("a", 1)
	r.AddCount("b", 3)
	if got := r.Count("b"); got != 5 {
		t.Fatalf("Count(b) = %d, want 5", got)
	}
	var buf bytes.Buffer
	r.Report(&buf, time.Second)
	out := buf.String()
	ia, ib := strings.Index(out, "count a: 1"), strings.Index(out, "count b: 5")
	if ia < 0 || ib < 0 || ia > ib {
		t.Fatalf("report lacks sorted counters:\n%s", out)
	}
}

func TestCountersNoopWithoutRecorder(t *testing.T) {
	SetActive(nil)
	Count("x") // must not panic
	var nilRec *Recorder
	nilRec.AddCount("x", 1)
	if nilRec.Count("x") != 0 {
		t.Fatal("nil recorder counted")
	}
	r := New()
	SetActive(r)
	defer SetActive(nil)
	Count("x")
	AddCount("x", 2)
	if got := r.Count("x"); got != 3 {
		t.Fatalf("Count(x) = %d, want 3", got)
	}
}
