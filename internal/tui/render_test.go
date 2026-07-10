package tui

import (
	"regexp"
	"strings"
	"testing"

	"keyghost/internal/layout"
	"keyghost/internal/profile"
	"keyghost/internal/protocol"
	"keyghost/internal/theme"
)

func TestRenderLayoutHighlightsPressedKeys(t *testing.T) {
	m := NewModel()
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeKeyDown, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(0), Label: "A"})

	out := RenderLayout(m, layout.Layout{
		Name: "test",
		Unit: 4,
		Keys: []layout.Keycap{
			{ID: "a", Label: "A", KeyCode: 0, X: 0, Y: 0, W: 1, H: 1},
			{ID: "b", Label: "B", KeyCode: 11, X: 1, Y: 0, W: 1, H: 1},
		},
	})

	if !strings.Contains(out, "[*A*") {
		t.Fatalf("expected pressed A to be highlighted, got:\n%s", out)
	}
	if !strings.Contains(out, "[B") {
		t.Fatalf("expected unpressed B to render, got:\n%s", out)
	}
	if !strings.Contains(out, "Layout: test") {
		t.Fatalf("expected layout name in status, got:\n%s", out)
	}
}

func TestRenderLayoutShowsHistoryAndModifiers(t *testing.T) {
	m := NewModel()
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeKeyDown, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(0), Label: "A", Modifiers: protocol.Modifiers{Shift: true, Command: true}})

	out := RenderLayout(m, layout.Layout{Name: "test", Unit: 4, Keys: []layout.Keycap{{ID: "a", Label: "A", KeyCode: 0, W: 1, H: 1}}})

	if !strings.Contains(out, "modifiers: shift,command") {
		t.Fatalf("expected aggregate modifiers, got:\n%s", out)
	}
	if !strings.Contains(out, "history: A") {
		t.Fatalf("expected history, got:\n%s", out)
	}
}

func TestRenderLayoutShowsAllStatusBarStates(t *testing.T) {
	keyboard := layout.Layout{Name: "test", Unit: 4, Keys: []layout.Keycap{{ID: "a", Label: "A", KeyCode: 0, W: 1, H: 1}}}
	cases := []struct {
		name  string
		model *Model
		want  string
	}{
		{name: "starting", model: NewModel(), want: "status=starting"},
		{name: "waitingPermission", model: modelAfterEvents(protocol.Event{Version: 1, Type: protocol.TypePermissionDenied, Seq: 1, SessionID: "s1", Source: protocol.SourceMacOSAgent}), want: "status=waitingPermission"},
		{name: "connected", model: modelAfterEvents(protocol.Event{Version: 1, Type: protocol.TypeHeartbeat, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, TimestampMs: 1000}), want: "status=connected"},
		{name: "degraded", model: modelAfterEvents(
			protocol.Event{Version: 1, Type: protocol.TypeHeartbeat, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, TimestampMs: 1000},
			protocol.Event{Version: 1, Type: protocol.TypeHeartbeat, Seq: 3, SessionID: "s1", Source: protocol.SourceMock, TimestampMs: 1100},
		), want: "status=degraded"},
		{name: "disconnected", model: disconnectedModel("socketEOF"), want: "status=disconnected reason=socketEOF"},
		{name: "error", model: errorModel(), want: "status=error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := RenderLayout(tc.model, keyboard)
			if !strings.Contains(out, tc.want) {
				t.Fatalf("expected %q in status line, got:\n%s", tc.want, out)
			}
		})
	}
}

func modelAfterEvents(events ...protocol.Event) *Model {
	m := NewModel()
	for _, ev := range events {
		m.Apply(ev)
	}
	return m
}

func disconnectedModel(reason string) *Model {
	m := NewModel()
	m.Disconnect(reason)
	return m
}

func errorModel() *Model {
	m := NewModel()
	m.status = StatusError
	return m
}

func TestDebugViewShowsKeyCodeAndTimestamp(t *testing.T) {
	m := NewModel()
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeKeyDown, Seq: 7, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(40), Label: "K", TimestampMs: 1234})

	out := RenderDebug(m)
	if !strings.Contains(out, "Event Type: keyDown") || !strings.Contains(out, "KeyCode: 40") || !strings.Contains(out, "TimestampMs: 1234") {
		t.Fatalf("expected debug details, got:\n%s", out)
	}
}

func TestDebugViewKeepsLastKeyEventAfterHeartbeat(t *testing.T) {
	m := NewModel()
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeKeyDown, Seq: 7, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(53), Label: "Escape", TimestampMs: 1234})
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeHeartbeat, Seq: 8, SessionID: "s1", Source: protocol.SourceMock, TimestampMs: 2234})

	out := RenderDebug(m)
	if !strings.Contains(out, "Event Type: heartbeat") {
		t.Fatalf("expected last event to be heartbeat, got:\n%s", out)
	}
	if !strings.Contains(out, "Last Key Event Type: keyDown") || !strings.Contains(out, "Last KeyCode: 53") {
		t.Fatalf("expected last key event to survive heartbeat, got:\n%s", out)
	}
}

func TestDebugViewShowsLastControlEvent(t *testing.T) {
	m := NewModel()
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeControl, Seq: 9, SessionID: "s1", Source: protocol.SourceMock, ControlID: "encoder0", Action: "press", TimestampMs: 1234})

	out := RenderDebug(m)
	if !strings.Contains(out, "Event Type: control") || !strings.Contains(out, "Last Control ID: encoder0") || !strings.Contains(out, "Last Control Action: press") {
		t.Fatalf("expected control debug details, got:\n%s", out)
	}
}

func TestRenderLayoutWithThemeStylesActiveKey(t *testing.T) {
	m := NewModel()
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeKeyDown, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(0), Label: "A"})

	out := RenderLayoutWithTheme(m, layout.Layout{
		Name: "test",
		Unit: 4,
		Keys: []layout.Keycap{{ID: "a", Label: "A", KeyCode: 0, W: 1, H: 1}},
	}, theme.Theme{Colors: map[string]string{"keyActiveFg": "0", "keyActiveBg": "4"}})

	if !strings.Contains(out, "\x1b[") {
		t.Fatalf("expected ANSI styling in themed render, got:\n%q", out)
	}
}

func TestRenderProfileUsesRoundedKeycapsAndScopedBackground(t *testing.T) {
	m := NewModel()
	p := profile.Profile{
		Version:   1,
		ProfileID: "profile",
		Name:      "profile",
		Layout: profile.LayoutSpec{Unit: 4, Keys: []profile.Key{
			{ID: "m0_0", X: 0, Y: 0, W: 1, H: 1, Enabled: true, Visible: true},
			{ID: "m0_1", X: 1, Y: 0, W: 1, H: 1, Enabled: true, Visible: true},
		}},
		Bindings: profile.BindingsFile{Entries: map[string]profile.Binding{
			"m0_0": {Label: "Q", Input: profile.Input{Type: "none"}},
			"m0_1": {Label: "W", Input: profile.Input{Type: "none"}},
		}},
		Colors: profile.ColorsFile{KeyGroups: map[string]string{"m0_0": "alpha", "m0_1": "any"}, Colors: profile.DefaultColors()},
	}

	out := RenderProfile(m, p)
	if !strings.Contains(out, "╭────╮") || !strings.Contains(out, "╰────╯") {
		t.Fatalf("expected rounded keycaps, got:\n%s", out)
	}
	if !strings.Contains(out, "48;2;216;216;213") {
		t.Fatalf("expected keycap internal background color, got:\n%q", out)
	}
	if strings.Contains(out, "\x1b[48;2;216;216;213m \x1b[0m\x1b[38") {
		t.Fatalf("expected spacing between keycaps to stay unstyled, got:\n%q", out)
	}
	if strings.Contains(out, "pinky • ring") || strings.Contains(out, "last:") || strings.Contains(out, "pressed:") || strings.Contains(out, "history:") {
		t.Fatalf("expected profile render to hide footer details, got:\n%s", out)
	}
}

func TestRenderProfileUsesXCoordinatesForSpacing(t *testing.T) {
	m := NewModel()
	p := profile.Profile{
		Version:   1,
		ProfileID: "profile",
		Name:      "profile",
		Layout: profile.LayoutSpec{Unit: 4, Keys: []profile.Key{
			{ID: "m0_0", X: 0, Y: 0, W: 1, H: 1, Enabled: true, Visible: true},
			{ID: "m0_1", X: 2, Y: 0, W: 1, H: 1, Enabled: true, Visible: true},
		}},
		Bindings: profile.BindingsFile{Entries: map[string]profile.Binding{
			"m0_0": {Label: "A", Input: profile.Input{Type: "none"}},
			"m0_1": {Label: "B", Input: profile.Input{Type: "none"}},
		}},
		Colors: profile.ColorsFile{Colors: profile.DefaultColors()},
	}

	out := stripANSI(RenderProfile(m, p))
	if !strings.Contains(out, "╭────╮        ╭────╮") {
		t.Fatalf("expected x coordinate gap to affect rendering, got:\n%s", out)
	}
}

func TestRenderProfileSupportsTallKeys(t *testing.T) {
	m := NewModel()
	p := profile.Profile{
		Version:   1,
		ProfileID: "profile",
		Name:      "profile",
		Layout: profile.LayoutSpec{Unit: 4, Keys: []profile.Key{
			{ID: "m0_0", X: 1, Y: 0, W: 1, H: 2, Enabled: true, Visible: true},
			{ID: "m1_0", X: 0, Y: 1, W: 1, H: 1, Enabled: true, Visible: true},
		}},
		Bindings: profile.BindingsFile{Entries: map[string]profile.Binding{
			"m0_0": {Label: "Ent", Interactive: true, Input: profile.Input{Type: "system", KeyCode: keyCode(76)}},
			"m1_0": {Label: "1", Input: profile.Input{Type: "none"}},
		}},
		Colors: profile.ColorsFile{Colors: profile.DefaultColors()},
	}

	out := stripANSI(RenderProfile(m, p))
	if strings.Count(out, "Ent") != 1 {
		t.Fatalf("expected one tall key label, got:\n%s", out)
	}
	if !strings.Contains(out, "╭────╮ │Ent │") {
		t.Fatalf("expected lower row key to share lines with tall key, got:\n%s", out)
	}
}

func TestRenderProfileShowsEncoderControls(t *testing.T) {
	m := NewModel()
	p := profile.Profile{
		Version:   1,
		ProfileID: "profile",
		Name:      "profile",
		Layout: profile.LayoutSpec{
			Unit: 4,
			Keys: []profile.Key{
				{ID: "m0_0", X: 0, Y: 0, W: 1, H: 1, Enabled: true, Visible: true},
			},
			Controls: []profile.Control{
				{ID: "encoder0", Type: "encoder", Label: "Vol", X: 1, Y: 0, W: 1, H: 1, Enabled: true, Visible: true},
			},
		},
		Bindings: profile.BindingsFile{Entries: map[string]profile.Binding{
			"m0_0": {Label: "Esc", Input: profile.Input{Type: "none"}},
		}},
		Colors: profile.ColorsFile{Colors: profile.DefaultColors()},
	}

	out := stripANSI(RenderProfile(m, p))
	if !strings.Contains(out, "Esc") || !strings.Contains(out, "Vol") {
		t.Fatalf("expected key and encoder control labels, got:\n%s", out)
	}
}

func TestRenderProfileActiveControlUsesPressedColors(t *testing.T) {
	m := NewModel()
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeControl, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, ControlID: "encoder0", Action: "clockwise"})
	p := profile.Profile{
		Version:   1,
		ProfileID: "profile",
		Name:      "profile",
		Layout: profile.LayoutSpec{
			Unit: 4,
			Controls: []profile.Control{
				{ID: "encoder0", Type: "encoder", Label: "Vol", X: 0, Y: 0, W: 1, H: 1, Enabled: true, Visible: true},
			},
		},
		Colors: profile.ColorsFile{Colors: profile.DefaultColors()},
	}

	out := RenderProfile(m, p)
	if !strings.Contains(out, "48;2;240;192;45") {
		t.Fatalf("expected active control to use pressed background color, got:\n%q", out)
	}
}

func TestRenderProfilePressedUsesPressedColors(t *testing.T) {
	m := NewModel()
	m.Apply(protocol.Event{Version: 1, Type: protocol.TypeKeyDown, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(12), Label: "Q"})
	p := profile.Profile{
		Version:   1,
		ProfileID: "profile",
		Name:      "profile",
		Layout:    profile.LayoutSpec{Unit: 4, Keys: []profile.Key{{ID: "m0_0", X: 0, Y: 0, W: 1, H: 1, Enabled: true, Visible: true}}},
		Bindings: profile.BindingsFile{Entries: map[string]profile.Binding{
			"m0_0": {Label: "Q", Interactive: true, Input: profile.Input{Type: "system", KeyCode: keyCode(12)}},
		}},
		Colors: profile.ColorsFile{Colors: profile.DefaultColors()},
	}

	out := RenderProfile(m, p)
	if !strings.Contains(out, "48;2;240;192;45") {
		t.Fatalf("expected pressed background color, got:\n%q", out)
	}
}

func TestRenderProfileUsesAnimatedEffectFrame(t *testing.T) {
	m := NewModel()
	effects, ok := profile.EffectPreset("breathing")
	if !ok {
		t.Fatal("expected breathing effect")
	}
	p := profile.Profile{
		Version:   1,
		ProfileID: "profile",
		Name:      "profile",
		Layout:    profile.LayoutSpec{Unit: 4, Keys: []profile.Key{{ID: "m0_0", X: 0, Y: 0, W: 1, H: 1, Enabled: true, Visible: true}}},
		Bindings: profile.BindingsFile{Entries: map[string]profile.Binding{
			"m0_0": {Label: "Q", Input: profile.Input{Type: "none"}},
		}},
		Colors:  profile.ColorsFile{Colors: profile.DefaultColors()},
		Effects: profile.EffectsFile{Effects: effects},
	}

	out := RenderProfileWithOptions(m, p, RenderOptions{FrameMs: 250})
	if !strings.Contains(out, "48;2;") {
		t.Fatalf("expected animated background color, got:\n%q", out)
	}
}

func stripANSI(s string) string {
	re := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	return re.ReplaceAllString(s, "")
}

func TestRenderProfileTruncatesLongLabels(t *testing.T) {
	m := NewModel()
	p := profile.Profile{
		Version:   1,
		ProfileID: "profile",
		Name:      "profile",
		Layout:    profile.LayoutSpec{Unit: 4, Keys: []profile.Key{{ID: "m0_0", X: 0, Y: 0, W: 1, H: 1, Enabled: true, Visible: true}}},
		Bindings: profile.BindingsFile{Entries: map[string]profile.Binding{
			"m0_0": {Label: "Backspace", Input: profile.Input{Type: "none"}},
		}},
		Colors: profile.ColorsFile{Colors: profile.DefaultColors()},
	}

	out := RenderProfile(m, p)
	if !strings.Contains(out, "Back") {
		t.Fatalf("expected truncated label, got:\n%s", out)
	}
}

func TestRenderProfileCanShowKeyIDsAndMatrix(t *testing.T) {
	m := NewModel()
	p := profile.Profile{
		Version:   1,
		ProfileID: "profile",
		Name:      "profile",
		Layout: profile.LayoutSpec{Unit: 4, Keys: []profile.Key{{
			ID: "m0_0", Matrix: "0,0", X: 0, Y: 0, W: 1, H: 1, Enabled: true, Visible: true,
		}, {
			ID: "m0_10", Matrix: "0,10", X: 1, Y: 0, W: 1, H: 1, Enabled: true, Visible: true,
		}}},
		Bindings: profile.BindingsFile{Entries: map[string]profile.Binding{
			"m0_0":  {Label: "Esc", Input: profile.Input{Type: "none"}},
			"m0_10": {Label: "F10", Input: profile.Input{Type: "none"}},
		}},
		Colors: profile.ColorsFile{Colors: profile.DefaultColors()},
	}

	ids := stripANSI(RenderProfileWithOptions(m, p, RenderOptions{ShowKeyIDs: true}))
	if !strings.Contains(ids, "m0_0") || !strings.Contains(ids, "m0_10") {
		t.Fatalf("expected key id in render, got:\n%s", ids)
	}

	matrix := stripANSI(RenderProfileWithOptions(m, p, RenderOptions{ShowMatrix: true}))
	if !strings.Contains(matrix, "0,0") || !strings.Contains(matrix, "0,10") {
		t.Fatalf("expected matrix in render, got:\n%s", matrix)
	}
}
