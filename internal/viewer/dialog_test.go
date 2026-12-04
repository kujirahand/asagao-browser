//go:build browser

package viewer

import (
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// showDialog はフレーム側が応答するまでブロックし、応答をそのまま返す。
func TestShowDialogBlocksUntilAnswered(t *testing.T) {
	st := &browserState{}
	gen := st.navGen
	type result struct {
		text string
		ok   bool
	}
	done := make(chan result, 1)
	go func() {
		text, ok := st.showDialog(scripting.DialogRequest{Kind: scripting.DialogConfirm, Message: "ok?"}, gen)
		done <- result{text, ok}
	}()
	// 登録されるまで少し待つ。
	var d *dialogState
	for i := 0; i < 100; i++ {
		if d = st.currentDialog(); d != nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if d == nil {
		t.Fatal("dialog was not registered")
	}
	if d.req.Message != "ok?" {
		t.Fatalf("message = %q, want %q", d.req.Message, "ok?")
	}
	select {
	case <-done:
		t.Fatal("showDialog returned before an answer")
	default:
	}
	st.answerDialog(d, "", true)
	select {
	case r := <-done:
		if !r.ok {
			t.Fatalf("answer ok = false, want true")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("showDialog did not return after the answer")
	}
	if st.currentDialog() != nil {
		t.Fatal("dialog was not cleared after the answer")
	}
	// 二重応答は無視される。
	st.answerDialog(d, "", false)
}

// 古い世代のダイアログ要求は表示せず、既定応答を即座に返す。
func TestShowDialogStaleGeneration(t *testing.T) {
	st := &browserState{}
	st.navGen = 3
	if _, ok := st.showDialog(scripting.DialogRequest{Kind: scripting.DialogConfirm, Message: "x"}, 2); ok {
		t.Fatal("stale confirm: ok = true, want false")
	}
	if _, ok := st.showDialog(scripting.DialogRequest{Kind: scripting.DialogPrompt, Message: "x"}, 2); ok {
		t.Fatal("stale prompt: ok = true, want false")
	}
	if st.currentDialog() != nil {
		t.Fatal("stale request registered a dialog")
	}
}

// cancelDialog はブロック中の showDialog をキャンセルで解放する。
func TestCancelDialogUnblocks(t *testing.T) {
	st := &browserState{}
	done := make(chan bool, 1)
	go func() {
		_, ok := st.showDialog(scripting.DialogRequest{Kind: scripting.DialogPrompt, Message: "name?"}, st.navGen)
		done <- ok
	}()
	for i := 0; i < 100 && st.currentDialog() == nil; i++ {
		time.Sleep(5 * time.Millisecond)
	}
	st.cancelDialog()
	select {
	case ok := <-done:
		if ok {
			t.Fatal("cancelled prompt: ok = true, want false")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("showDialog did not return after cancelDialog")
	}
	if st.dialogEscape() {
		t.Fatal("dialogEscape with no dialog returned true")
	}
}
