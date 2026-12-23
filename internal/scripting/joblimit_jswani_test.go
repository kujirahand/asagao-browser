//go:build asagao_js

package scripting

import (
	"testing"
	"time"
)

// TestJobLimitEventsTime records the WPT failure shape of Issue
// #888 in miniature: a job whose script catches the stage-1
// catchable interrupt and finishes "normally" still leaves a
// structured record of the firing, so a host judging the job's
// output can tell the result was produced under a fired limit.
func TestJobLimitEventsTime(t *testing.T) {
	logs := &syncLog{}
	s := startSession(emptyDoc(t), nil, nil, logs.add, realClock{}, 100*time.Millisecond, 0)
	defer s.close()
	s.run([]Script{{Name: "busy", Source: `try { for (;;) {} } catch (e) {}`}})
	s.sync(func() {})
	evs := s.jobLimitEvents()
	var found *JobLimitEvent
	for i := range evs {
		if evs[i].Kind == "time" {
			found = &evs[i]
		}
	}
	if found == nil {
		t.Fatalf("no time-limit event recorded: %v", evs)
	}
	if found.Job != "busy" {
		t.Errorf("event job = %q, want %q", found.Job, "busy")
	}
	if found.Stage < 1 || found.Stage > 3 {
		t.Errorf("event stage = %d, want 1..3", found.Stage)
	}
}

// TestJobLimitEventsMemory records a memory-limit firing the same
// structured way, with the allocating job's name.
func TestJobLimitEventsMemory(t *testing.T) {
	logs := &syncLog{}
	s := startSession(emptyDoc(t), nil, nil, logs.add, realClock{}, 30*time.Second, 8<<20)
	defer s.close()
	s.run([]Script{{Name: "alloc", Source: `
		globalThis.keep = [];
		for (;;) { keep.push("x".repeat(100000)); }
	`}})
	s.sync(func() {})
	evs := s.jobLimitEvents()
	for _, e := range evs {
		if e.Kind == "memory" && e.Job == "alloc" {
			return
		}
	}
	t.Fatalf("no memory-limit event for job %q recorded: %v", "alloc", evs)
}

// TestJobLimitEventsNone: a job that stays within its limits leaves
// no record.
func TestJobLimitEventsNone(t *testing.T) {
	logs := &syncLog{}
	s := startSession(emptyDoc(t), nil, nil, logs.add, realClock{}, time.Minute, 0)
	defer s.close()
	s.run([]Script{{Name: "quick", Source: `globalThis.x = 1 + 1;`}})
	s.sync(func() {})
	if evs := s.jobLimitEvents(); len(evs) != 0 {
		t.Fatalf("quick job recorded limit events: %v", evs)
	}
}
