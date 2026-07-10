package tui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"keyghost/internal/layout"
	"keyghost/internal/profile"
	"keyghost/internal/protocol"
	"keyghost/internal/theme"
)

type EventMsg struct {
	Event protocol.Event
}

type HeartbeatTimeoutMsg struct {
	NowMs int64
}

type FrameMsg struct {
	NowMs int64
}

type DisconnectMsg struct {
	Reason string
}

type ErrorMsg struct {
	Err error
}

type TeaModel struct {
	State         *Model
	Keyboard      layout.Layout
	Layouts       []layout.Layout
	LayoutIndex   int
	Theme         *theme.Theme
	Profile       *profile.Profile
	RenderOptions RenderOptions
	Debug         bool
	SelectedIndex int
	Err           error
}

func NewTeaModel(state *Model, keyboard layout.Layout) TeaModel {
	return TeaModel{
		State:    state,
		Keyboard: keyboard,
	}
}

func (m TeaModel) Init() tea.Cmd {
	return nil
}

func (m TeaModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "ctrl+d":
			m.Debug = !m.Debug
			return m, nil
		case "m":
			if len(m.Layouts) > 1 {
				m.LayoutIndex = (m.LayoutIndex + 1) % len(m.Layouts)
				m.Keyboard = m.Layouts[m.LayoutIndex]
				m.SelectedIndex = 0
				m.Err = nil
			}
			return m, nil
		}
	case EventMsg:
		m.State.Apply(msg.Event)
		return m, nil
	case HeartbeatTimeoutMsg:
		m.State.CheckHeartbeatTimeout(msg.NowMs)
		return m, nil
	case FrameMsg:
		m.RenderOptions.FrameMs = msg.NowMs
		return m, nil
	case DisconnectMsg:
		m.State.Disconnect(msg.Reason)
		return m, nil
	case ErrorMsg:
		m.Err = msg.Err
		m.State.status = StatusError
		return m, nil
	}
	return m, nil
}

func (m TeaModel) View() string {
	view := RenderLayoutWithOptions(m.State, m.Keyboard, RenderOptions{})
	if m.Profile != nil {
		view = RenderProfileWithOptions(m.State, *m.Profile, m.RenderOptions)
	} else if m.Theme != nil {
		view = RenderLayoutWithThemeAndOptions(m.State, m.Keyboard, *m.Theme, RenderOptions{})
	}
	if m.Debug {
		view += RenderDebug(m.State)
	}
	if m.Err != nil {
		view += fmt.Sprintf("error: %v\n", m.Err)
	}
	return view
}
