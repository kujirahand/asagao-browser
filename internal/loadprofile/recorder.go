// Package loadprofile records a page-load time breakdown (Issue #627,
// 案0): how long each phase of loading and rendering a page took, so the
// slowest phases are visible before anyone optimises them.
//
// A Recorder keeps two kinds of phases. Exclusive phases (fetch, parse,
// css, script, layout, paint) partition the work: their sum plus the
// reported "other" remainder equals the total wall time. Sub phases
// (text, image) are measured inside an exclusive phase — text shaping
// inside layout, image decoding inside layout or paint — and are
// reported as a breakdown ("うち") of their parent, which is recorded
// gross (sub phases included), so the accounting above still holds.
//
// Recording is opt-in: nothing in this package runs unless a caller
// creates a Recorder (and, for the deep call sites, installs it with
// SetActive). A nil Recorder is a safe no-op everywhere.
package loadprofile

import (
	"fmt"
	"io"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Phase is one stage of loading and rendering a page.
type Phase string

// The phases of a page load. Fetch, Parse, CSS, Script, Layout and
// Paint are exclusive; Text and Image are sub phases.
const (
	PhaseFetch  Phase = "fetch"
	PhaseParse  Phase = "parse"
	PhaseCSS    Phase = "css"
	PhaseScript Phase = "script"
	PhaseLayout Phase = "layout"
	PhaseText   Phase = "text"
	PhaseImage  Phase = "image"
	PhaseSettle Phase = "settle"
	PhasePaint  Phase = "paint"
)

var labels = map[Phase]string{
	PhaseFetch:  "取得",
	PhaseParse:  "HTMLパース",
	PhaseCSS:    "CSS",
	PhaseScript: "JS実行",
	PhaseLayout: "レイアウト",
	PhaseText:   "テキスト計測",
	PhaseImage:  "画像デコード",
	PhaseSettle: "静穏待ち",
	PhasePaint:  "描画",
}

// Label returns the Japanese display label of p.
func Label(p Phase) string {
	if label, ok := labels[p]; ok {
		return label
	}
	return string(p)
}

// Entry is one exclusive phase and its total recorded duration.
type Entry struct {
	Phase    Phase
	Label    string
	Duration time.Duration
}

// Recorder accumulates phase durations. It is safe for concurrent use:
// layout and raster work run on several goroutines.
type Recorder struct {
	mu        sync.Mutex
	exclusive map[Phase]time.Duration
	sub       map[Phase]time.Duration
	// counts maps name -> *atomic.Int64 so hot counters take no mutex.
	counts sync.Map
	// textDepth is the nesting depth of EnterTextTiming calls.
	textDepth atomic.Int32
}

// New returns an empty Recorder.
func New() *Recorder {
	return &Recorder{
		exclusive: make(map[Phase]time.Duration),
		sub:       make(map[Phase]time.Duration),
	}
}

// AddCount adds n to the named event counter (Issue #658). Counters
// say how often something ran (layout passes, cache hits, measuring
// calls), which a time breakdown alone cannot show. A nil Recorder is
// a no-op. Hot call sites use the package-level Count, which costs one
// atomic load when profiling is off.
func (r *Recorder) AddCount(name string, n int64) {
	if r == nil {
		return
	}
	if c, ok := r.counts.Load(name); ok {
		c.(*atomic.Int64).Add(n)
		return
	}
	c, _ := r.counts.LoadOrStore(name, new(atomic.Int64))
	c.(*atomic.Int64).Add(n)
}

// Count returns the value of the named counter.
func (r *Recorder) Count(name string) int64 {
	if r == nil {
		return 0
	}
	if c, ok := r.counts.Load(name); ok {
		return c.(*atomic.Int64).Load()
	}
	return 0
}

// AddExclusive adds d to the exclusive phase p. A negative d counts as 0.
func (r *Recorder) AddExclusive(p Phase, d time.Duration) {
	if r == nil {
		return
	}
	if d < 0 {
		d = 0
	}
	r.mu.Lock()
	r.exclusive[p] += d
	r.mu.Unlock()
}

// AddSub adds d to the sub phase p. A negative d counts as 0.
func (r *Recorder) AddSub(p Phase, d time.Duration) {
	if r == nil {
		return
	}
	if d < 0 {
		d = 0
	}
	r.mu.Lock()
	r.sub[p] += d
	r.mu.Unlock()
}

func noopEnd() {}

// EnterTextTiming starts a text-measurement span and returns the function
// that ends it. Spans nest (paragraphs > Measure > BreakLines); only the
// outermost span adds its wall time to PhaseText, so nested calls are not
// counted twice. A nil Recorder returns a no-op.
func (r *Recorder) EnterTextTiming() func() {
	if r == nil {
		return noopEnd
	}
	if r.textDepth.Add(1) != 1 {
		return func() { r.textDepth.Add(-1) }
	}
	start := time.Now()
	return func() {
		r.textDepth.Add(-1)
		r.AddSub(PhaseText, time.Since(start))
	}
}

// TimeExclusive runs fn and adds its wall time to the exclusive phase p.
func (r *Recorder) TimeExclusive(p Phase, fn func()) {
	if r == nil {
		if fn != nil {
			fn()
		}
		return
	}
	start := time.Now()
	defer func() { r.AddExclusive(p, time.Since(start)) }()
	if fn != nil {
		fn()
	}
}

// TimeSub runs fn and adds its wall time to the sub phase p.
func (r *Recorder) TimeSub(p Phase, fn func()) {
	if r == nil {
		if fn != nil {
			fn()
		}
		return
	}
	start := time.Now()
	defer func() { r.AddSub(p, time.Since(start)) }()
	if fn != nil {
		fn()
	}
}

// Exclusive returns the total recorded for the exclusive phase p.
func (r *Recorder) Exclusive(p Phase) time.Duration {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.exclusive[p]
}

// SubTotal returns the total recorded for the sub phase p.
func (r *Recorder) SubTotal(p Phase) time.Duration {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sub[p]
}

// Entries returns the exclusive phases sorted by duration, longest
// first; equal durations are ordered by phase name so the order is
// stable.
func (r *Recorder) Entries() []Entry {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	entries := make([]Entry, 0, len(r.exclusive))
	for p, d := range r.exclusive {
		entries = append(entries, Entry{Phase: p, Label: Label(p), Duration: d})
	}
	r.mu.Unlock()
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Duration == entries[j].Duration {
			return entries[i].Phase < entries[j].Phase
		}
		return entries[i].Duration > entries[j].Duration
	})
	return entries
}

// Report writes the breakdown to w: the total, the exclusive phases
// longest first with their share of total, the sub phases as an
// indented breakdown, and the "other" remainder (total minus the
// exclusive sum, clamped at 0) so the lines always add up to total.
func (r *Recorder) Report(w io.Writer, total time.Duration) {
	if r == nil {
		return
	}
	entries := r.Entries()
	r.mu.Lock()
	sub := make(map[Phase]time.Duration, len(r.sub))
	for p, d := range r.sub {
		sub[p] = d
	}
	r.mu.Unlock()

	fmt.Fprintf(w, "load-breakdown total=%s\n", formatDuration(total))
	var exclusiveTotal time.Duration
	for _, e := range entries {
		exclusiveTotal += e.Duration
		fmt.Fprintf(w, "load-breakdown   %s (%s): %s (%.1f%%)\n",
			e.Label, e.Phase, formatDuration(e.Duration), percent(e.Duration, total))
	}
	subPhases := make([]Phase, 0, len(sub))
	for p := range sub {
		subPhases = append(subPhases, p)
	}
	sort.Slice(subPhases, func(i, j int) bool { return subPhases[i] < subPhases[j] })
	for _, p := range subPhases {
		fmt.Fprintf(w, "load-breakdown     うち %s (%s): %s\n",
			Label(p), p, formatDuration(sub[p]))
	}
	other := total - exclusiveTotal
	if other < 0 {
		other = 0
	}
	fmt.Fprintf(w, "load-breakdown   その他 (other): %s (%.1f%%)\n",
		formatDuration(other), percent(other, total))

	var names []string
	counts := make(map[string]int64)
	r.counts.Range(func(k, v any) bool {
		names = append(names, k.(string))
		counts[k.(string)] = v.(*atomic.Int64).Load()
		return true
	})
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(w, "load-breakdown   count %s: %d\n", name, counts[name])
	}
}

func formatDuration(d time.Duration) string {
	return d.Round(time.Microsecond).String()
}

func percent(d, total time.Duration) float64 {
	if total <= 0 {
		return 0
	}
	return float64(d) * 100 / float64(total)
}

// The active recorder is how deep call sites (text measurement, image
// decoding) report sub phases without threading a Recorder through
// every signature. Profiling is intended for single-page processing
// such as headless rendering; concurrent page loads in one process
// would share one recorder.
var active atomic.Pointer[Recorder]

// SetActive installs r as the active recorder; nil clears it.
func SetActive(r *Recorder) { active.Store(r) }

// Active returns the active recorder, or nil when profiling is off.
func Active() *Recorder { return active.Load() }

// Count adds 1 to the named counter of the active recorder, if any.
// With profiling off it is one atomic load.
func Count(name string) { AddCount(name, 1) }

// AddCount adds n to the named counter of the active recorder, if any.
func AddCount(name string, n int64) {
	if r := Active(); r != nil {
		r.AddCount(name, n)
	}
}

// EnterTextTiming starts a text-measurement span on the active recorder;
// see Recorder.EnterTextTiming. With profiling off it is one atomic load.
func EnterTextTiming() func() { return Active().EnterTextTiming() }

// AddSub adds d to the sub phase p of the active recorder, if any.
func AddSub(p Phase, d time.Duration) {
	if r := Active(); r != nil {
		r.AddSub(p, d)
	}
}
