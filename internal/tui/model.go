package tui

import "keyghost/internal/protocol"

const (
	StatusStarting          = "starting"
	StatusWaitingPermission = "waitingPermission"
	StatusConnected         = "connected"
	StatusDisconnected      = "disconnected"
	StatusDegraded          = "degraded"
	StatusError             = "error"

	ReasonHeartbeatTimeout = "heartbeatTimeout"

	WarningDroppedEvent = "dropped"
	WarningOutOfOrder   = "out-of-order"

	HeartbeatTimeoutMs int64 = 3000

	MaxHistoryItems    = 100
	MaxSeqWarningItems = 50
)

type SeqWarning struct {
	Kind     string
	Expected int64
	Got      int64
}

type Model struct {
	status           string
	disconnectReason string
	sessionID        string
	lastSeq          int64
	lastHeartbeatMs  int64
	pressed          map[int]protocol.Event
	history          []string
	warnings         []SeqWarning
	lastEvent        *protocol.Event
	lastKeyEvent     *protocol.Event
	lastControlEvent *protocol.Event
	modifiers        protocol.Modifiers
}

func NewModel() *Model {
	return &Model{
		status:  StatusStarting,
		pressed: map[int]protocol.Event{},
	}
}

func (m *Model) Apply(ev protocol.Event) {
	if m.sessionID != "" && ev.SessionID != "" && ev.SessionID != m.sessionID {
		m.clearPressed()
		m.lastSeq = 0
	}
	if ev.SessionID != "" {
		m.sessionID = ev.SessionID
	}

	m.checkSeq(ev.Seq)
	m.lastEvent = &ev
	if ev.IsKeyEvent() {
		m.lastKeyEvent = &ev
	}
	if ev.IsControlEvent() {
		m.lastControlEvent = &ev
	}
	if ev.Modifiers != (protocol.Modifiers{}) {
		m.modifiers = ev.Modifiers
	}

	switch ev.Type {
	case protocol.TypePermissionDenied:
		m.status = StatusWaitingPermission
		m.clearPressed()
	case protocol.TypeHeartbeat, protocol.TypeAgentReady:
		m.markConnected()
		m.disconnectReason = ""
		m.lastHeartbeatMs = ev.TimestampMs
	case protocol.TypeKeyDown:
		m.markConnected()
		m.disconnectReason = ""
		m.lastHeartbeatMs = ev.TimestampMs
		if ev.KeyCode == nil {
			return
		}
		if !ev.IsRepeat {
			if _, exists := m.pressed[*ev.KeyCode]; !exists {
				m.appendHistory(labelFor(ev))
			}
		}
		m.pressed[*ev.KeyCode] = ev
	case protocol.TypeKeyUp:
		m.markConnected()
		m.disconnectReason = ""
		m.lastHeartbeatMs = ev.TimestampMs
		if ev.KeyCode != nil {
			delete(m.pressed, *ev.KeyCode)
		}
	case protocol.TypeFlagsChanged:
		m.markConnected()
		m.disconnectReason = ""
		m.lastHeartbeatMs = ev.TimestampMs
		if ev.KeyCode != nil {
			m.clearReleasedModifierSides(ev.Modifiers)
			if anyModifier(ev.Modifiers) {
				m.pressed[*ev.KeyCode] = ev
			} else {
				delete(m.pressed, *ev.KeyCode)
			}
		}
	case protocol.TypeControl:
		m.markConnected()
		m.disconnectReason = ""
		m.lastHeartbeatMs = ev.TimestampMs
		m.appendHistory(labelFor(ev))
	case protocol.TypeReset:
		m.clearPressed()
	}
}

func (m *Model) markConnected() {
	if m.status != StatusDegraded {
		m.status = StatusConnected
	}
}

func (m *Model) Disconnect(reason string) {
	m.status = StatusDisconnected
	m.disconnectReason = reason
	m.clearPressed()
}

func (m *Model) CheckHeartbeatTimeout(nowMs int64) {
	if m.lastHeartbeatMs == 0 {
		return
	}
	if nowMs-m.lastHeartbeatMs > HeartbeatTimeoutMs {
		m.Disconnect(ReasonHeartbeatTimeout)
	}
}

func (m *Model) IsPressed(keyCode int) bool {
	_, ok := m.pressed[keyCode]
	return ok
}

func (m *Model) IsControlActive(controlID string) bool {
	return m.lastControlEvent != nil && m.lastControlEvent.ControlID == controlID
}

func (m *Model) History() []string {
	return append([]string(nil), m.history...)
}

func (m *Model) SeqWarnings() []SeqWarning {
	return append([]SeqWarning(nil), m.warnings...)
}

func (m *Model) Status() string {
	return m.status
}

func (m *Model) DisconnectReason() string {
	return m.disconnectReason
}

func (m *Model) PressedLabels() []string {
	out := make([]string, 0, len(m.pressed))
	for _, ev := range m.pressed {
		out = append(out, labelFor(ev))
	}
	return out
}

func (m *Model) LastEvent() *protocol.Event {
	return m.lastEvent
}

func (m *Model) LastKeyEvent() *protocol.Event {
	return m.lastKeyEvent
}

func (m *Model) LastControlEvent() *protocol.Event {
	return m.lastControlEvent
}

func (m *Model) Modifiers() protocol.Modifiers {
	return m.modifiers
}

func (m *Model) checkSeq(seq int64) {
	if seq <= 0 {
		return
	}
	if m.lastSeq > 0 {
		expected := m.lastSeq + 1
		if seq > expected {
			m.appendSeqWarning(SeqWarning{Kind: WarningDroppedEvent, Expected: expected, Got: seq})
			m.status = StatusDegraded
		} else if seq <= m.lastSeq {
			m.appendSeqWarning(SeqWarning{Kind: WarningOutOfOrder, Expected: expected, Got: seq})
			m.status = StatusDegraded
		}
	}
	if seq > m.lastSeq {
		m.lastSeq = seq
	}
}

func (m *Model) clearPressed() {
	m.pressed = map[int]protocol.Event{}
	m.modifiers = protocol.Modifiers{}
}

func (m *Model) appendHistory(label string) {
	m.history = append(m.history, label)
	if len(m.history) > MaxHistoryItems {
		m.history = append([]string(nil), m.history[len(m.history)-MaxHistoryItems:]...)
	}
}

func (m *Model) appendSeqWarning(warning SeqWarning) {
	m.warnings = append(m.warnings, warning)
	if len(m.warnings) > MaxSeqWarningItems {
		m.warnings = append([]SeqWarning(nil), m.warnings[len(m.warnings)-MaxSeqWarningItems:]...)
	}
}

func (m *Model) clearReleasedModifierSides(mod protocol.Modifiers) {
	if !mod.Shift {
		delete(m.pressed, 56)
		delete(m.pressed, 60)
	}
	if !mod.Control {
		delete(m.pressed, 59)
		delete(m.pressed, 62)
	}
	if !mod.Option {
		delete(m.pressed, 58)
		delete(m.pressed, 61)
	}
	if !mod.Command {
		delete(m.pressed, 55)
		delete(m.pressed, 54)
	}
}

func labelFor(ev protocol.Event) string {
	if ev.Label != "" {
		return ev.Label
	}
	if ev.ControlID != "" {
		if ev.Action != "" {
			return ev.ControlID + ":" + ev.Action
		}
		return ev.ControlID
	}
	if ev.KeyCode != nil {
		return "keyCode"
	}
	return ev.Type
}

func anyModifier(mod protocol.Modifiers) bool {
	return mod.Shift || mod.Control || mod.Option || mod.Command || mod.CapsLock || mod.Fn
}
