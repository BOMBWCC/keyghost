package protocol

import (
	"encoding/json"
	"testing"
)

func TestParseKeyDownEvent(t *testing.T) {
	raw := []byte(`{"version":1,"type":"keyDown","seq":12,"sessionId":"kg-test","source":"mock","keyCode":0,"label":"A","modifiers":{"shift":true,"control":false,"option":false,"command":false,"capsLock":false,"fn":false},"isRepeat":false,"timestampMs":1782384000123}`)

	var ev Event
	if err := json.Unmarshal(raw, &ev); err != nil {
		t.Fatalf("unmarshal event: %v", err)
	}

	if ev.Version != 1 || ev.Type != TypeKeyDown || ev.Seq != 12 || ev.SessionID != "kg-test" || ev.Source != SourceMock {
		t.Fatalf("unexpected event header: %#v", ev)
	}
	if ev.KeyCode == nil || *ev.KeyCode != 0 {
		t.Fatalf("expected keyCode 0, got %#v", ev.KeyCode)
	}
	if !ev.Modifiers.Shift || ev.Modifiers.Command {
		t.Fatalf("unexpected modifiers: %#v", ev.Modifiers)
	}
	if ev.TimestampMs != 1782384000123 {
		t.Fatalf("unexpected timestampMs: %d", ev.TimestampMs)
	}
}

func TestHeartbeatDoesNotRequireKeyCode(t *testing.T) {
	raw := []byte(`{"version":1,"type":"heartbeat","seq":13,"sessionId":"kg-test","source":"macos-agent","timestampMs":1782384001123}`)

	var ev Event
	if err := json.Unmarshal(raw, &ev); err != nil {
		t.Fatalf("unmarshal heartbeat: %v", err)
	}

	if ev.Type != TypeHeartbeat {
		t.Fatalf("expected heartbeat, got %q", ev.Type)
	}
	if ev.KeyCode != nil {
		t.Fatalf("heartbeat should not require keyCode, got %#v", ev.KeyCode)
	}
}

func TestParseControlEvent(t *testing.T) {
	raw := []byte(`{"version":1,"type":"control","seq":20,"sessionId":"mock-session","source":"mock","controlId":"encoder0","action":"clockwise","timestampMs":1782384002123}`)

	var ev Event
	if err := json.Unmarshal(raw, &ev); err != nil {
		t.Fatalf("unmarshal control event: %v", err)
	}

	if !ev.IsControlEvent() {
		t.Fatalf("expected control event, got %#v", ev)
	}
	if ev.ControlID != "encoder0" || ev.Action != "clockwise" {
		t.Fatalf("unexpected control payload: %#v", ev)
	}
	if ev.KeyCode != nil {
		t.Fatalf("control event should not require keyCode, got %#v", ev.KeyCode)
	}
}
