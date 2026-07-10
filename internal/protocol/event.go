package protocol

const (
	Version = 1

	TypeKeyDown          = "keyDown"
	TypeKeyUp            = "keyUp"
	TypeFlagsChanged     = "flagsChanged"
	TypeControl          = "control"
	TypeHeartbeat        = "heartbeat"
	TypeAgentReady       = "agentReady"
	TypePermissionDenied = "permissionDenied"
	TypeReset            = "reset"

	SourceMacOSAgent = "macos-agent"
	SourceMock       = "mock"
	SourceTerminal   = "terminal"

	ActionClockwise        = "clockwise"
	ActionCounterClockwise = "counterClockwise"
	ActionPress            = "press"
)

type Event struct {
	Version     int       `json:"version"`
	Type        string    `json:"type"`
	Seq         int64     `json:"seq"`
	SessionID   string    `json:"sessionId"`
	Source      string    `json:"source"`
	KeyCode     *int      `json:"keyCode,omitempty"`
	ControlID   string    `json:"controlId,omitempty"`
	Action      string    `json:"action,omitempty"`
	Label       string    `json:"label,omitempty"`
	Modifiers   Modifiers `json:"modifiers,omitempty"`
	IsRepeat    bool      `json:"isRepeat,omitempty"`
	TimestampMs int64     `json:"timestampMs"`
}

type Modifiers struct {
	Shift    bool `json:"shift"`
	Control  bool `json:"control"`
	Option   bool `json:"option"`
	Command  bool `json:"command"`
	CapsLock bool `json:"capsLock"`
	Fn       bool `json:"fn"`
}

func (e Event) IsKeyEvent() bool {
	return e.Type == TypeKeyDown || e.Type == TypeKeyUp || e.Type == TypeFlagsChanged
}

func (e Event) IsControlEvent() bool {
	return e.Type == TypeControl
}
