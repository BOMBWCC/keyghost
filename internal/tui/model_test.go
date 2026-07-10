package tui

import (
	"testing"

	"keyghost/internal/protocol"
)

func keyCode(v int) *int { return &v }

func TestPressedStateKeyDownAndKeyUp(t *testing.T) {
	m := NewModel()
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeKeyDown, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(0), Label: "A"})

	if !m.IsPressed(0) {
		t.Fatalf("expected A keyCode to be pressed")
	}

	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeKeyUp, Seq: 2, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(0), Label: "A"})
	if m.IsPressed(0) {
		t.Fatalf("expected A keyCode to be released")
	}
}

func TestRepeatKeyDownDoesNotDuplicateHistory(t *testing.T) {
	m := NewModel()
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeKeyDown, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(0), Label: "A"})
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeKeyDown, Seq: 2, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(0), Label: "A", IsRepeat: true})

	if got := len(m.History()); got != 1 {
		t.Fatalf("expected one history item, got %d: %#v", got, m.History())
	}
}

func TestSessionChangeClearsPressed(t *testing.T) {
	m := NewModel()
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeKeyDown, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(0), Label: "A", Modifiers: protocol.Modifiers{Command: true}})
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeHeartbeat, Seq: 1, SessionID: "s2", Source: protocol.SourceMock})

	if m.IsPressed(0) {
		t.Fatalf("expected pressed keys to clear on session change")
	}
	if m.Modifiers() != (protocol.Modifiers{}) {
		t.Fatalf("expected modifiers to clear on session change, got %#v", m.Modifiers())
	}
}

func TestFlagsChangedClearsBothPhysicalModifierSidesWhenAggregateFlagIsOff(t *testing.T) {
	m := NewModel()
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeFlagsChanged, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(56), Label: "Shift", Modifiers: protocol.Modifiers{Shift: true}})
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeFlagsChanged, Seq: 2, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(60), Label: "Shift", Modifiers: protocol.Modifiers{Shift: true}})

	if !m.IsPressed(56) || !m.IsPressed(60) {
		t.Fatalf("expected both shift keys to be pressed")
	}

	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeFlagsChanged, Seq: 3, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(56), Label: "Shift", Modifiers: protocol.Modifiers{Shift: false}})

	if m.IsPressed(56) || m.IsPressed(60) {
		t.Fatalf("expected both physical shift keys to clear when aggregate shift flag is off")
	}
}

func TestSeqWarningsDoNotPanic(t *testing.T) {
	m := NewModel()
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeHeartbeat, Seq: 1, SessionID: "s1", Source: protocol.SourceMock})
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeHeartbeat, Seq: 3, SessionID: "s1", Source: protocol.SourceMock})
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeHeartbeat, Seq: 2, SessionID: "s1", Source: protocol.SourceMock})

	warnings := m.SeqWarnings()
	if len(warnings) != 2 {
		t.Fatalf("expected dropped and out-of-order warnings, got %#v", warnings)
	}
	if warnings[0].Kind != WarningDroppedEvent || warnings[1].Kind != WarningOutOfOrder {
		t.Fatalf("unexpected warning kinds: %#v", warnings)
	}
	if m.Status() != StatusDegraded {
		t.Fatalf("expected seq warnings to leave model degraded, got %q", m.Status())
	}
}

func TestHeartbeatTimeoutDisconnectsAndClearsPressed(t *testing.T) {
	m := NewModel()
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeKeyDown, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(0), Label: "A", Modifiers: protocol.Modifiers{Shift: true}, TimestampMs: 1000})
	m.CheckHeartbeatTimeout(5001)

	if m.Status() != StatusDisconnected {
		t.Fatalf("expected disconnected status, got %q", m.Status())
	}
	if m.DisconnectReason() != ReasonHeartbeatTimeout {
		t.Fatalf("expected heartbeat timeout reason, got %q", m.DisconnectReason())
	}
	if m.IsPressed(0) {
		t.Fatalf("expected pressed keys to clear after heartbeat timeout")
	}
	if m.Modifiers() != (protocol.Modifiers{}) {
		t.Fatalf("expected modifiers to clear after heartbeat timeout, got %#v", m.Modifiers())
	}
}

func TestPermissionDeniedEntersWaitingPermissionAndClearsPressed(t *testing.T) {
	m := NewModel()
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeKeyDown, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(0), Label: "A"})
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypePermissionDenied, Seq: 2, SessionID: "s1", Source: protocol.SourceMacOSAgent})

	if m.Status() != StatusWaitingPermission {
		t.Fatalf("expected waitingPermission status, got %q", m.Status())
	}
	if m.IsPressed(0) {
		t.Fatalf("expected pressed keys to clear after permission denied")
	}
}

func TestControlEventConnectsAndDoesNotPressKeys(t *testing.T) {
	m := NewModel()
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeControl, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, ControlID: "encoder0", Action: "clockwise", TimestampMs: 1000})

	if m.Status() != StatusConnected {
		t.Fatalf("expected connected status, got %q", m.Status())
	}
	if !m.IsControlActive("encoder0") {
		t.Fatalf("expected encoder0 to be active")
	}
	if got := m.PressedLabels(); len(got) != 0 {
		t.Fatalf("control event should not add pressed keys, got %#v", got)
	}
	if got := m.History(); len(got) != 1 || got[0] != "encoder0:clockwise" {
		t.Fatalf("expected control history label, got %#v", got)
	}
}

func TestHistoryAndSeqWarningsAreBounded(t *testing.T) {
	m := NewModel()
	for i := 1; i <= MaxHistoryItems+10; i++ {
		code := i
		m.Apply(protocol.Event{Version: 1, Type: protocol.TypeKeyDown, Seq: int64(i), SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(code), Label: "K"})
	}
	if got := len(m.History()); got != MaxHistoryItems {
		t.Fatalf("expected bounded history length %d, got %d", MaxHistoryItems, got)
	}

	m = NewModel()
	for i := 1; i <= MaxSeqWarningItems+10; i++ {
		m.Apply(protocol.Event{Version: 1, Type: protocol.TypeHeartbeat, Seq: int64(i * 2), SessionID: "s1", Source: protocol.SourceMock})
	}
	if got := len(m.SeqWarnings()); got != MaxSeqWarningItems {
		t.Fatalf("expected bounded seq warning length %d, got %d", MaxSeqWarningItems, got)
	}
}
