package tui

import (
	"errors"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"keyghost/internal/layout"
	"keyghost/internal/protocol"
)

var errTest = errors.New("test error")

func TestTeaModelPlainQDoesNotQuit(t *testing.T) {
	model := NewTeaModel(NewModel(), layout.Layout{Name: "test", Unit: 4})

	_, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd != nil {
		t.Fatalf("expected plain q not to return a command")
	}
}

func TestTeaModelCtrlCQuits(t *testing.T) {
	model := NewTeaModel(NewModel(), layout.Layout{Name: "test", Unit: 4})

	_, cmd := model.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatalf("expected ctrl+c to return quit command")
	}
}

func TestTeaModelPlainDDoesNotToggleDebug(t *testing.T) {
	model := NewTeaModel(NewModel(), layout.Layout{Name: "test", Unit: 4})

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	next := updated.(TeaModel)
	if next.Debug {
		t.Fatalf("expected plain d not to enable debug")
	}
}

func TestTeaModelCtrlDTogglesDebug(t *testing.T) {
	model := NewTeaModel(NewModel(), layout.Layout{Name: "test", Unit: 4})

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyCtrlD})
	next := updated.(TeaModel)
	if !next.Debug {
		t.Fatalf("expected ctrl+d to enable debug")
	}
	if next.View() == "" || !contains(next.View(), "Debug") {
		t.Fatalf("expected debug state in view, got %q", next.View())
	}
}

func TestTeaModelAppliesProtocolEvent(t *testing.T) {
	model := NewTeaModel(NewModel(), layout.Layout{
		Name: "test",
		Unit: 4,
		Keys: []layout.Keycap{{ID: "a", Label: "A", KeyCode: 0, W: 1, H: 1}},
	})

	updated, _ := model.Update(EventMsg{Event: protocol.Event{Version: 1, Type: protocol.TypeKeyDown, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(0), Label: "A"}})
	next := updated.(TeaModel)
	if !next.State.IsPressed(0) {
		t.Fatalf("expected keyCode 0 to be pressed")
	}
}

func TestTeaModelPlainRDoesNotReload(t *testing.T) {
	model := NewTeaModel(NewModel(), layout.Layout{Name: "old", Unit: 4})

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	next := updated.(TeaModel)
	if next.Keyboard.Name != "old" {
		t.Fatalf("expected r to leave keyboard unchanged, got %q", next.Keyboard.Name)
	}
}

func TestTeaModelConfigEditKeysDoNotModifyLayout(t *testing.T) {
	model := NewTeaModel(NewModel(), layout.Layout{
		Name: "fixed", Unit: 4,
		Keys: []layout.Keycap{
			{ID: "a", Label: "A", KeyCode: 0, X: 0, Y: 0, W: 1, H: 1},
			{ID: "b", Label: "B", KeyCode: 11, X: 1, Y: 0, W: 1, H: 1},
		},
	})
	before := model.Keyboard

	for _, r := range []rune{'e', 'L', 'K', 'a', 'x', 's', 'b'} {
		updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		model = updated.(TeaModel)
	}

	if len(model.Keyboard.Keys) != len(before.Keys) || model.Keyboard.Keys[1].Label != before.Keys[1].Label || model.Keyboard.Keys[1].KeyCode != before.Keys[1].KeyCode {
		t.Fatalf("expected config edit keys to leave layout unchanged, got %#v", model.Keyboard)
	}
}

func TestTeaModelCyclesLayouts(t *testing.T) {
	model := NewTeaModel(NewModel(), layout.Layout{Name: "one", Unit: 4, Keys: []layout.Keycap{{ID: "a", Label: "A", KeyCode: 0, W: 1, H: 1}}})
	model.Layouts = []layout.Layout{
		{Name: "one", Unit: 4, Keys: []layout.Keycap{{ID: "a", Label: "A", KeyCode: 0, W: 1, H: 1}}},
		{Name: "two", Unit: 4, Keys: []layout.Keycap{{ID: "b", Label: "B", KeyCode: 11, W: 1, H: 1}}},
	}

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	next := updated.(TeaModel)
	if next.Keyboard.Name != "two" {
		t.Fatalf("expected second layout, got %q", next.Keyboard.Name)
	}
	if next.SelectedIndex != 0 {
		t.Fatalf("expected selection to reset, got %d", next.SelectedIndex)
	}
}

func TestTeaModelDisconnectMessageClearsPressed(t *testing.T) {
	state := NewModel()
	state.Apply(protocol.Event{Version: 1, Type: protocol.TypeKeyDown, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, KeyCode: keyCode(0), Label: "A"})
	model := NewTeaModel(state, layout.Layout{Name: "test", Unit: 4})

	updated, _ := model.Update(DisconnectMsg{Reason: "socketEOF"})
	next := updated.(TeaModel)
	if next.State.Status() != StatusDisconnected {
		t.Fatalf("expected disconnected status, got %q", next.State.Status())
	}
	if next.State.IsPressed(0) {
		t.Fatalf("expected pressed state to clear")
	}
}

func TestTeaModelErrorMessageSetsErrorStatus(t *testing.T) {
	model := NewTeaModel(NewModel(), layout.Layout{Name: "test", Unit: 4})

	updated, _ := model.Update(ErrorMsg{Err: errTest})
	next := updated.(TeaModel)
	if next.State.Status() != StatusError {
		t.Fatalf("expected error status, got %q", next.State.Status())
	}
	if next.Err == nil {
		t.Fatalf("expected error to be stored")
	}
}

func TestTeaModelFrameMessageUpdatesRenderOptions(t *testing.T) {
	model := NewTeaModel(NewModel(), layout.Layout{Name: "test", Unit: 4})

	updated, _ := model.Update(FrameMsg{NowMs: 1234})
	next := updated.(TeaModel)
	if next.RenderOptions.FrameMs != 1234 {
		t.Fatalf("expected frame timestamp to update, got %d", next.RenderOptions.FrameMs)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
