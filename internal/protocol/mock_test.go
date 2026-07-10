package protocol

import (
	"strings"
	"testing"
)

func TestReadJSONLines(t *testing.T) {
	input := strings.NewReader(`
{"version":1,"type":"keyDown","seq":1,"sessionId":"mock-session","source":"mock","keyCode":0,"label":"A","modifiers":{"shift":false,"control":false,"option":false,"command":false,"capsLock":false,"fn":false},"timestampMs":1000}
{"version":1,"type":"keyUp","seq":2,"sessionId":"mock-session","source":"mock","keyCode":0,"label":"A","modifiers":{"shift":false,"control":false,"option":false,"command":false,"capsLock":false,"fn":false},"timestampMs":1010}
{"version":1,"type":"control","seq":3,"sessionId":"mock-session","source":"mock","controlId":"encoder0","action":"clockwise","timestampMs":1020}
`)

	events, err := ReadJSONLines(input)
	if err != nil {
		t.Fatalf("read json lines: %v", err)
	}
	if len(events) != 3 {
		t.Fatalf("expected 3 events, got %d", len(events))
	}
	if events[0].Source != SourceMock || events[0].Type != TypeKeyDown {
		t.Fatalf("unexpected first event: %#v", events[0])
	}
	if events[2].Type != TypeControl || events[2].ControlID != "encoder0" || events[2].Action != "clockwise" {
		t.Fatalf("unexpected control event: %#v", events[2])
	}
}
