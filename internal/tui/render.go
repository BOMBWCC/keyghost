package tui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"keyghost/internal/layout"
	"keyghost/internal/profile"
	"keyghost/internal/protocol"
	"keyghost/internal/theme"
)

type KeyView struct {
	Label   string
	KeyCode int
}

type RenderOptions struct {
	SelectedKeyID string
	ShowKeyIDs    bool
	ShowMatrix    bool
	FrameMs       int64
}

var Phase0Keys = []KeyView{
	{Label: "A", KeyCode: 0},
	{Label: "B", KeyCode: 11},
	{Label: "C", KeyCode: 8},
	{Label: "Shift", KeyCode: 56},
	{Label: "Command", KeyCode: 55},
	{Label: "Space", KeyCode: 49},
}

func RenderPhase0(m *Model) string {
	keys := make([]layout.Keycap, 0, len(Phase0Keys))
	for idx, key := range Phase0Keys {
		keys = append(keys, layout.Keycap{ID: strings.ToLower(key.Label), Label: key.Label, KeyCode: key.KeyCode, X: float64(idx), Y: 0, W: 1, H: 1})
	}
	return RenderLayout(m, layout.Layout{Name: "Phase 0", Unit: 4, Keys: keys})
}

func RenderLayout(m *Model, keyboard layout.Layout) string {
	return renderLayout(m, keyboard, nil, RenderOptions{})
}

func RenderLayoutWithTheme(m *Model, keyboard layout.Layout, uiTheme theme.Theme) string {
	return renderLayout(m, keyboard, &uiTheme, RenderOptions{})
}

func RenderLayoutWithOptions(m *Model, keyboard layout.Layout, options RenderOptions) string {
	return renderLayout(m, keyboard, nil, options)
}

func RenderLayoutWithThemeAndOptions(m *Model, keyboard layout.Layout, uiTheme theme.Theme, options RenderOptions) string {
	return renderLayout(m, keyboard, &uiTheme, options)
}

func RenderProfile(m *Model, p profile.Profile) string {
	return RenderProfileWithOptions(m, p, RenderOptions{})
}

func RenderProfileWithOptions(m *Model, p profile.Profile, options RenderOptions) string {
	var b strings.Builder
	status := m.Status()
	if reason := m.DisconnectReason(); reason != "" {
		status += " reason=" + reason
	}
	fmt.Fprintf(&b, "KeyGhost | status=%s | Profile: %s\n", status, p.Name)
	if status == StatusWaitingPermission {
		fmt.Fprintf(&b, "  Grant Accessibility permission to the terminal or keyghost-agent to start detecting keys\n")
	}

	visibleKeys := visibleProfileKeys(p.Layout.Keys)
	visibleControls := visibleProfileControls(p.Layout.Controls)
	maxLine := 0
	for _, key := range visibleKeys {
		if bottom := profileKeyStartLine(key) + profileKeyVisibleHeight(key); bottom > maxLine {
			maxLine = bottom
		}
	}
	for _, control := range visibleControls {
		if bottom := profileControlStartLine(control) + profileControlVisibleHeight(control); bottom > maxLine {
			maxLine = bottom
		}
	}
	for line := 0; line < maxLine; line++ {
		row := visibleProfileItemsAtLine(visibleKeys, visibleControls, line)
		if len(row) == 0 {
			continue
		}
		cursor := 0
		for _, item := range row {
			start := item.startColumn(p)
			if start > cursor {
				b.WriteString(strings.Repeat(" ", start-cursor))
			}
			b.WriteString(item.renderLine(m, p, line, options))
			cursor = start + item.visibleWidth(p, options)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func renderLayout(m *Model, keyboard layout.Layout, uiTheme *theme.Theme, options RenderOptions) string {
	var b strings.Builder
	status := m.Status()
	if reason := m.DisconnectReason(); reason != "" {
		status += " reason=" + reason
	}
	fmt.Fprintf(&b, "KeyGhost | status=%s | Layout: %s\n", status, keyboard.Name)
	if status == StatusWaitingPermission {
		fmt.Fprintf(&b, "  Grant Accessibility permission to the terminal or keyghost-agent to start detecting keys\n")
	}

	keys := append([]layout.Keycap(nil), keyboard.Keys...)
	sort.SliceStable(keys, func(i, j int) bool {
		if keys[i].Y == keys[j].Y {
			return keys[i].X < keys[j].X
		}
		return keys[i].Y < keys[j].Y
	})

	currentRow := 0.0
	for idx, key := range keys {
		if idx > 0 && key.Y != currentRow {
			b.WriteString("\n")
			currentRow = key.Y
		}
		label := key.Label
		if m.IsPressed(key.KeyCode) {
			label = "*" + label + "*"
		}
		if options.SelectedKeyID == key.ID {
			label = ">" + label + "<"
		}
		cell := fmt.Sprintf("%-*s", keyCellWidth(key), label)
		if uiTheme != nil {
			cell = styleKey(cell, m.IsPressed(key.KeyCode), *uiTheme)
		}
		fmt.Fprintf(&b, "[%s]", cell)
	}
	b.WriteString("\n")

	appendDetails(&b, m)
	return b.String()
}

func appendDetails(b *strings.Builder, m *Model) {
	if last := m.LastEvent(); last != nil {
		fmt.Fprintf(b, "last: type=%s seq=%d sessionId=%s source=%s", last.Type, last.Seq, last.SessionID, last.Source)
		if last.KeyCode != nil {
			fmt.Fprintf(b, " keyCode=%d", *last.KeyCode)
		}
		b.WriteString("\n")
	}

	pressed := m.PressedLabels()
	sort.Strings(pressed)
	fmt.Fprintf(b, "pressed: %s\n", strings.Join(pressed, ", "))
	fmt.Fprintf(b, "modifiers: %s\n", modifierString(m.Modifiers()))
	fmt.Fprintf(b, "history: %s\n", strings.Join(m.History(), ", "))

	warnings := m.SeqWarnings()
	if len(warnings) == 0 {
		b.WriteString("seq warnings: none\n")
	} else {
		parts := make([]string, 0, len(warnings))
		for _, warning := range warnings {
			parts = append(parts, fmt.Sprintf("%s expected=%d got=%d", warning.Kind, warning.Expected, warning.Got))
		}
		fmt.Fprintf(b, "seq warnings: %s\n", strings.Join(parts, "; "))
	}
}

func keyCellWidth(key layout.Keycap) int {
	width := int(key.W * 6)
	if width < 6 {
		width = 6
	}
	if width > 24 {
		width = 24
	}
	return width
}

func renderProfileKeyLine(m *Model, p profile.Profile, key profile.Key, line int, options RenderOptions) string {
	innerWidth := profileInnerWidthWithOptions(p, key, options)
	height := profileKeyVisibleHeight(key)
	pressed := false
	if keyCode, ok := p.KeyCodeFor(key); ok {
		pressed = m.IsPressed(keyCode)
	}
	colors := p.ResolveColorsAt(key, pressed, options.FrameMs)
	switch {
	case line == 0:
		return styleText("╭"+strings.Repeat("─", innerWidth)+"╮", colors.Border, "")
	case line == height-1:
		return styleText("╰"+strings.Repeat("─", innerWidth)+"╯", colors.Border, "")
	default:
		label := ""
		if line == height/2 {
			label = profileDisplayLabel(p, key, options)
			label = fitLabel(label, innerWidth)
		}
		labelWidth := len([]rune(label))
		left := (innerWidth - labelWidth) / 2
		right := innerWidth - labelWidth - left
		return styleText("│", colors.Border, "") +
			styleText(strings.Repeat(" ", left)+label+strings.Repeat(" ", right), colors.Fg, colors.Bg) +
			styleText("│", colors.Border, "")
	}
}

func profileDisplayLabel(p profile.Profile, key profile.Key, options RenderOptions) string {
	if options.ShowMatrix {
		return key.Matrix
	}
	if options.ShowKeyIDs {
		return key.ID
	}
	return p.BindingFor(key.ID).Label
}

func visibleProfileKeys(keys []profile.Key) []profile.Key {
	out := make([]profile.Key, 0, len(keys))
	for _, key := range keys {
		if key.Enabled && key.Visible {
			out = append(out, key)
		}
	}
	return out
}

func visibleProfileControls(controls []profile.Control) []profile.Control {
	out := make([]profile.Control, 0, len(controls))
	for _, control := range controls {
		if control.Enabled && control.Visible {
			out = append(out, control)
		}
	}
	return out
}

type profileRenderItem struct {
	key     *profile.Key
	control *profile.Control
}

func visibleProfileItemsAtLine(keys []profile.Key, controls []profile.Control, line int) []profileRenderItem {
	out := make([]profileRenderItem, 0, len(keys)+len(controls))
	for _, key := range keys {
		start := profileKeyStartLine(key)
		if line >= start && line < start+profileKeyVisibleHeight(key) {
			keyCopy := key
			out = append(out, profileRenderItem{key: &keyCopy})
		}
	}
	for _, control := range controls {
		start := profileControlStartLine(control)
		if line >= start && line < start+profileControlVisibleHeight(control) {
			controlCopy := control
			out = append(out, profileRenderItem{control: &controlCopy})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].x() == out[j].x() {
			return out[i].y() < out[j].y()
		}
		return out[i].x() < out[j].x()
	})
	return out
}

func (item profileRenderItem) x() float64 {
	if item.key != nil {
		return item.key.X
	}
	return item.control.X
}

func (item profileRenderItem) y() float64 {
	if item.key != nil {
		return item.key.Y
	}
	return item.control.Y
}

func (item profileRenderItem) startColumn(p profile.Profile) int {
	if item.key != nil {
		return profileKeyStartColumn(p, *item.key)
	}
	return profileControlStartColumn(p, *item.control)
}

func (item profileRenderItem) visibleWidth(p profile.Profile, options RenderOptions) int {
	if item.key != nil {
		return profileKeyVisibleWidthWithOptions(p, *item.key, options)
	}
	return profileControlVisibleWidthWithOptions(p, *item.control, options)
}

func (item profileRenderItem) renderLine(m *Model, p profile.Profile, line int, options RenderOptions) string {
	if item.key != nil {
		return renderProfileKeyLine(m, p, *item.key, line-profileKeyStartLine(*item.key), options)
	}
	return renderProfileControlLine(m, p, *item.control, line-profileControlStartLine(*item.control), options)
}

func profileKeyStartColumn(p profile.Profile, key profile.Key) int {
	return int(key.X * profileCellWidth(p))
}

func profileControlStartColumn(p profile.Profile, control profile.Control) int {
	return int(control.X * profileCellWidth(p))
}

func profileKeyStartLine(key profile.Key) int {
	return int(key.Y * 3)
}

func profileControlStartLine(control profile.Control) int {
	return int(control.Y * 3)
}

func profileKeyVisibleHeight(key profile.Key) int {
	height := int(key.H * 3)
	if height < 3 {
		height = 3
	}
	return height
}

func profileControlVisibleHeight(control profile.Control) int {
	height := int(control.H * 3)
	if height < 3 {
		height = 3
	}
	return height
}

func profileKeyVisibleWidth(p profile.Profile, key profile.Key) int {
	return profileKeyVisibleWidthWithOptions(p, key, RenderOptions{})
}

func profileKeyVisibleWidthWithOptions(p profile.Profile, key profile.Key, options RenderOptions) int {
	width := int(key.W * profileCellWidth(p))
	if width < 5 {
		width = 5
	}
	if options.ShowKeyIDs || options.ShowMatrix {
		labelWidth := len([]rune(profileDisplayLabel(p, key, options))) + 3
		if width < labelWidth {
			width = labelWidth
		}
	}
	return width - 1
}

func profileInnerWidth(p profile.Profile, key profile.Key) int {
	return profileKeyVisibleWidth(p, key) - 2
}

func profileInnerWidthWithOptions(p profile.Profile, key profile.Key, options RenderOptions) int {
	return profileKeyVisibleWidthWithOptions(p, key, options) - 2
}

func renderProfileControlLine(m *Model, p profile.Profile, control profile.Control, line int, options RenderOptions) string {
	innerWidth := profileControlInnerWidthWithOptions(p, control, options)
	height := profileControlVisibleHeight(control)
	colors := p.Colors.Colors.Defaults
	if m.IsControlActive(control.ID) {
		colors = activeControlColors(colors)
	}
	switch {
	case line == 0:
		return styleText("╭"+strings.Repeat("─", innerWidth)+"╮", colors.Border, "")
	case line == height-1:
		return styleText("╰"+strings.Repeat("─", innerWidth)+"╯", colors.Border, "")
	default:
		label := ""
		if line == height/2 {
			label = profileControlDisplayLabel(control, options)
			label = fitLabel(label, innerWidth)
		}
		labelWidth := len([]rune(label))
		left := (innerWidth - labelWidth) / 2
		right := innerWidth - labelWidth - left
		return styleText("│", colors.Border, "") +
			styleText(strings.Repeat(" ", left)+label+strings.Repeat(" ", right), colors.Fg, colors.Bg) +
			styleText("│", colors.Border, "")
	}
}

func activeControlColors(colors profile.ColorSpec) profile.ColorSpec {
	if colors.PressedFg != "" {
		colors.Fg = colors.PressedFg
	}
	if colors.PressedBg != "" {
		colors.Bg = colors.PressedBg
	}
	if colors.PressedBorder != "" {
		colors.Border = colors.PressedBorder
	}
	return colors
}

func profileControlDisplayLabel(control profile.Control, options RenderOptions) string {
	if options.ShowKeyIDs {
		return control.ID
	}
	if control.Label != "" {
		return control.Label
	}
	switch control.Type {
	case "encoder":
		return "Knob"
	default:
		return control.Type
	}
}

func profileControlVisibleWidthWithOptions(p profile.Profile, control profile.Control, options RenderOptions) int {
	width := int(control.W * profileCellWidth(p))
	if width < 5 {
		width = 5
	}
	if options.ShowKeyIDs {
		labelWidth := len([]rune(profileControlDisplayLabel(control, options))) + 3
		if width < labelWidth {
			width = labelWidth
		}
	}
	return width - 1
}

func profileControlInnerWidthWithOptions(p profile.Profile, control profile.Control, options RenderOptions) int {
	return profileControlVisibleWidthWithOptions(p, control, options) - 2
}

func profileCellWidth(p profile.Profile) float64 {
	unit := p.Layout.Unit
	if unit <= 0 {
		unit = 4
	}
	return unit + 3
}

func fitLabel(label string, width int) string {
	runes := []rune(label)
	if len(runes) <= width {
		return label
	}
	return string(runes[:width])
}

func styleKey(label string, active bool, uiTheme theme.Theme) string {
	fg := uiTheme.Colors["keyNormalFg"]
	bg := uiTheme.Colors["keyNormalBg"]
	if active {
		fg = uiTheme.Colors["keyActiveFg"]
		bg = uiTheme.Colors["keyActiveBg"]
	}
	codes := ansiCodes(fg, true)
	codes = append(codes, ansiCodes(bg, false)...)
	if len(codes) == 0 {
		return label
	}
	return "\x1b[" + strings.Join(codes, ";") + "m" + label + "\x1b[0m"
}

func styleText(text, fg, bg string) string {
	codes := ansiCodes(fg, true)
	codes = append(codes, ansiCodes(bg, false)...)
	if len(codes) == 0 {
		return text
	}
	return "\x1b[" + strings.Join(codes, ";") + "m" + text + "\x1b[0m"
}

func ansiCodes(color string, foreground bool) []string {
	if color == "" || color == "default" {
		return nil
	}
	if n, err := strconv.Atoi(color); err == nil && n >= 0 && n <= 15 {
		if foreground {
			if n < 8 {
				return []string{strconv.Itoa(30 + n)}
			}
			return []string{strconv.Itoa(90 + n - 8)}
		}
		if n < 8 {
			return []string{strconv.Itoa(40 + n)}
		}
		return []string{strconv.Itoa(100 + n - 8)}
	}
	if strings.HasPrefix(color, "#") && len(color) == 7 {
		r, rErr := strconv.ParseInt(color[1:3], 16, 64)
		g, gErr := strconv.ParseInt(color[3:5], 16, 64)
		b, bErr := strconv.ParseInt(color[5:7], 16, 64)
		if rErr == nil && gErr == nil && bErr == nil {
			prefix := "38"
			if !foreground {
				prefix = "48"
			}
			return []string{prefix, "2", strconv.FormatInt(r, 10), strconv.FormatInt(g, 10), strconv.FormatInt(b, 10)}
		}
	}
	return nil
}

func RenderDebug(m *Model) string {
	var b strings.Builder
	b.WriteString("Debug\n")
	if last := m.LastEvent(); last != nil {
		fmt.Fprintf(&b, "Event Type: %s\n", last.Type)
		if last.KeyCode != nil {
			fmt.Fprintf(&b, "KeyCode: %d\n", *last.KeyCode)
		}
		fmt.Fprintf(&b, "Label: %s\n", last.Label)
		fmt.Fprintf(&b, "Modifiers: %s\n", modifierString(last.Modifiers))
		fmt.Fprintf(&b, "Repeat: %t\n", last.IsRepeat)
		fmt.Fprintf(&b, "Seq: %d\n", last.Seq)
		fmt.Fprintf(&b, "SessionID: %s\n", last.SessionID)
		fmt.Fprintf(&b, "Source: %s\n", last.Source)
		fmt.Fprintf(&b, "TimestampMs: %d\n", last.TimestampMs)
	}
	if lastKey := m.LastKeyEvent(); lastKey != nil {
		fmt.Fprintf(&b, "Last Key Event Type: %s\n", lastKey.Type)
		if lastKey.KeyCode != nil {
			fmt.Fprintf(&b, "Last KeyCode: %d\n", *lastKey.KeyCode)
		}
		fmt.Fprintf(&b, "Last Key Label: %s\n", lastKey.Label)
		fmt.Fprintf(&b, "Last Key Seq: %d\n", lastKey.Seq)
	}
	if lastControl := m.LastControlEvent(); lastControl != nil {
		fmt.Fprintf(&b, "Last Control ID: %s\n", lastControl.ControlID)
		fmt.Fprintf(&b, "Last Control Action: %s\n", lastControl.Action)
		fmt.Fprintf(&b, "Last Control Seq: %d\n", lastControl.Seq)
	}
	pressed := m.PressedLabels()
	sort.Strings(pressed)
	fmt.Fprintf(&b, "Pressed: %s\n", strings.Join(pressed, ", "))
	return b.String()
}

func modifierString(mod protocol.Modifiers) string {
	var parts []string
	if mod.Shift {
		parts = append(parts, "shift")
	}
	if mod.Control {
		parts = append(parts, "control")
	}
	if mod.Option {
		parts = append(parts, "option")
	}
	if mod.Command {
		parts = append(parts, "command")
	}
	if mod.CapsLock {
		parts = append(parts, "capsLock")
	}
	if mod.Fn {
		parts = append(parts, "fn")
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, ",")
}
