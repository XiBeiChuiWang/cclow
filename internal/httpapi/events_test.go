package httpapi

import (
	"encoding/json"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func TestBufferedDeltasSuppressedAfterDurableReplay(t *testing.T) {
	var gate deltaGate
	d := core.Delta{RunID: "r", MessageID: "m", AttemptID: "a", Text: "old"}
	if !gate.allow(d) {
		t.Fatal("live delta suppressed")
	}
	raw, _ := json.Marshal(core.Message{ID: "m", RunID: "r"})
	gate.observe(core.Event{Type: "message.committed", RunID: "r", Data: raw})
	if gate.allow(d) {
		t.Fatal("buffered text may append after committed text")
	}
	gate.observe(core.Event{Type: "run.failed", RunID: "r"})
	if gate.allow(core.Delta{RunID: "r", MessageID: "other"}) {
		t.Fatal("terminal run emits stale delta")
	}
	if !gate.allow(core.Delta{RunID: "new", MessageID: "new"}) {
		t.Fatal("unrelated run suppressed")
	}
}
