package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"keyghost/internal/layout"
	"keyghost/internal/profile"
	"keyghost/internal/protocol"
	"keyghost/internal/tui"
)

func TestDefaultAgentCommandUsesSwiftPMWhenNoBuiltAgentExists(t *testing.T) {
	cmd, err := agentCommandWithBuiltPath("", "/tmp/keyghost.sock", "/tmp/does-not-exist-keyghost-agent")
	if err != nil {
		t.Fatalf("agent command: %v", err)
	}
	if cmd.Path == "" {
		t.Fatalf("expected command path")
	}
	wantArgs := []string{"swift", "run", "--package-path", "agent-macos", "keyghost-agent", "--socket", "/tmp/keyghost.sock"}
	if len(cmd.Args) != len(wantArgs) {
		t.Fatalf("unexpected args: %#v", cmd.Args)
	}
	for i := range wantArgs {
		if cmd.Args[i] != wantArgs[i] {
			t.Fatalf("arg %d: expected %q, got %q; all args %#v", i, wantArgs[i], cmd.Args[i], cmd.Args)
		}
	}
}

func TestAgentCommandUsesExplicitAgentPath(t *testing.T) {
	cmd, err := agentCommandWithBuiltPath("/tmp/keyghost-agent", "/tmp/keyghost.sock", "/tmp/does-not-matter")
	if err != nil {
		t.Fatalf("agent command: %v", err)
	}
	if cmd.Path != "/tmp/keyghost-agent" {
		t.Fatalf("expected explicit path, got %q", cmd.Path)
	}
	if len(cmd.Args) != 3 || cmd.Args[1] != "--socket" || cmd.Args[2] != "/tmp/keyghost.sock" {
		t.Fatalf("unexpected args: %#v", cmd.Args)
	}
}

func TestAgentCommandMatchesExecCommandShape(t *testing.T) {
	cmd, err := agentCommandWithBuiltPath("", "/tmp/keyghost.sock", "/tmp/does-not-exist-keyghost-agent")
	if err != nil {
		t.Fatalf("agent command: %v", err)
	}
	expected := exec.Command("swift", "run", "--package-path", "agent-macos", "keyghost-agent", "--socket", "/tmp/keyghost.sock")
	if cmd.Path != expected.Path {
		t.Fatalf("expected path %q, got %q", expected.Path, cmd.Path)
	}
}

func TestDefaultAgentCommandUsesBuiltAgentWhenPresent(t *testing.T) {
	path := t.TempDir() + "/keyghost-agent"
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd, err := agentCommandWithBuiltPath("", "/tmp/keyghost.sock", path)
	if err != nil {
		t.Fatalf("agent command: %v", err)
	}
	if cmd.Path != path {
		t.Fatalf("expected built agent path %q, got %q", path, cmd.Path)
	}
}

func TestAgentCommandFindsAgentNextToExecutable(t *testing.T) {
	dir := t.TempDir()
	exePath := filepath.Join(dir, "keyghost")
	agentPath := filepath.Join(dir, "keyghost-agent")
	if err := os.WriteFile(exePath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agentPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldExecutable := osExecutable
	osExecutable = func() (string, error) { return exePath, nil }
	defer func() { osExecutable = oldExecutable }()

	cmd, err := agentCommandWithBuiltPath("", "/tmp/keyghost.sock", filepath.Join(t.TempDir(), "missing-agent"))
	if err != nil {
		t.Fatalf("agent command: %v", err)
	}
	if cmd.Path != agentPath {
		t.Fatalf("expected adjacent agent path %q, got %q", agentPath, cmd.Path)
	}
}

func TestStopAgentProcessWaitsAfterInterrupt(t *testing.T) {
	cmd := exec.Command("sh", "-c", "trap 'exit 0' INT; while true; do sleep 1; done")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := stopAgentProcess(cmd, time.Second); err != nil {
		t.Fatalf("stop agent: %v", err)
	}
	if processExists(cmd.Process.Pid) {
		t.Fatalf("expected process to be gone")
	}
}

func TestStopAgentProcessKillsAfterTimeout(t *testing.T) {
	cmd := exec.Command("sh", "-c", "trap '' INT; while true; do sleep 1; done")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := stopAgentProcess(cmd, 10*time.Millisecond); err != nil {
		t.Fatalf("stop agent: %v", err)
	}
	if processExists(cmd.Process.Pid) {
		t.Fatalf("expected process to be gone")
	}
}

func TestRunSocketReturnsWhenAgentExitsBeforeConnecting(t *testing.T) {
	p, err := profile.LoadFile("../../profiles/presets/80/profile.json")
	if err != nil {
		t.Fatalf("load profile: %v", err)
	}
	runtime := runtimeView{
		ProfilePath:   "../../profiles/presets/80/profile.json",
		Keyboard:      p.ToLayout(),
		LayoutChoices: []layout.Layout{p.ToLayout()},
		Profile:       &p,
	}
	agentPath := filepath.Join(t.TempDir(), "agent")
	if err := os.WriteFile(agentPath, []byte("#!/bin/sh\nexit 42\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	socketPath := filepath.Join("/tmp", fmt.Sprintf("kg-test-agent-exit-%d.sock", time.Now().UnixNano()))
	_ = os.Remove(socketPath)
	defer os.Remove(socketPath)

	start := time.Now()
	err = runSocket(socketPath, agentPath, tui.NewModel(), runtime, false, 0, false)
	if err == nil {
		t.Fatalf("expected agent exit error")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("expected early agent exit to return quickly, took %s with err %v", elapsed, err)
	}
	if !strings.Contains(err.Error(), "agent exited before connecting") {
		t.Fatalf("expected agent early-exit error, got %v", err)
	}
}

func TestRunSocketReadsJSONLinesAndClearsPressedOnEOF(t *testing.T) {
	p, err := profile.LoadFile("../../profiles/presets/80/profile.json")
	if err != nil {
		t.Fatalf("load profile: %v", err)
	}
	runtime := runtimeView{
		ProfilePath:   "../../profiles/presets/80/profile.json",
		Keyboard:      p.ToLayout(),
		LayoutChoices: []layout.Layout{p.ToLayout()},
		Profile:       &p,
	}
	model := tui.NewModel()
	socketPath := filepath.Join("/tmp", fmt.Sprintf("kg-test-%d.sock", time.Now().UnixNano()))
	_ = os.Remove(socketPath)
	defer os.Remove(socketPath)
	clientDone := make(chan error, 1)
	go func() {
		clientDone <- writeSocketJSONL(socketPath, `{"version":1,"type":"keyDown","seq":1,"sessionId":"s1","source":"mock","keyCode":0,"label":"A","timestampMs":1000}`)
	}()

	if err := runSocket(socketPath, "-", model, runtime, false, 0, false); err != nil {
		t.Fatalf("run socket: %v", err)
	}
	if err := <-clientDone; err != nil {
		t.Fatalf("fake client: %v", err)
	}
	if model.Status() != tui.StatusDisconnected || model.DisconnectReason() != "socketEOF" {
		t.Fatalf("expected socket EOF disconnect, got status=%q reason=%q", model.Status(), model.DisconnectReason())
	}
	if model.IsPressed(0) {
		t.Fatalf("expected pressed state to clear after socket EOF")
	}
	if _, err := os.Stat(socketPath); !os.IsNotExist(err) {
		t.Fatalf("expected socket file to be removed after runSocket exit, got %v", err)
	}
}

func TestRunSocketMaxRuntimeExitsAndRemovesSocket(t *testing.T) {
	p, err := profile.LoadFile("../../profiles/presets/80/profile.json")
	if err != nil {
		t.Fatalf("load profile: %v", err)
	}
	runtime := runtimeView{
		ProfilePath:   "../../profiles/presets/80/profile.json",
		Keyboard:      p.ToLayout(),
		LayoutChoices: []layout.Layout{p.ToLayout()},
		Profile:       &p,
	}
	model := tui.NewModel()
	socketPath := filepath.Join("/tmp", fmt.Sprintf("kg-test-max-runtime-%d.sock", time.Now().UnixNano()))
	_ = os.Remove(socketPath)
	defer os.Remove(socketPath)
	clientDone := make(chan error, 1)
	go func() {
		clientDone <- writeSocketJSONLAndHold(socketPath, `{"version":1,"type":"heartbeat","seq":1,"sessionId":"s1","source":"mock","timestampMs":1000}`, 250*time.Millisecond)
	}()

	if err := runSocket(socketPath, "-", model, runtime, false, 100*time.Millisecond, false); err != nil {
		t.Fatalf("run socket: %v", err)
	}
	if err := <-clientDone; err != nil {
		t.Fatalf("fake client: %v", err)
	}
	if model.Status() != tui.StatusDisconnected || model.DisconnectReason() != "maxRuntime" {
		t.Fatalf("expected max runtime disconnect, got status=%q reason=%q", model.Status(), model.DisconnectReason())
	}
	if _, err := os.Stat(socketPath); !os.IsNotExist(err) {
		t.Fatalf("expected socket file to be removed after max runtime exit, got %v", err)
	}
}

func writeSocketJSONL(socketPath, line string) error {
	return writeSocketJSONLAndHold(socketPath, line, 0)
}

func writeSocketJSONLAndHold(socketPath, line string, hold time.Duration) error {
	deadline := time.Now().Add(time.Second)
	for {
		conn, err := net.Dial("unix", socketPath)
		if err == nil {
			defer conn.Close()
			if _, err = fmt.Fprintln(conn, line); err != nil {
				return err
			}
			if hold > 0 {
				time.Sleep(hold)
			}
			return nil
		}
		if time.Now().After(deadline) {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func processExists(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil
}

func TestGhosttyStatusDetectsEnvironment(t *testing.T) {
	t.Setenv("TERM_PROGRAM", "ghostty")
	t.Setenv("GHOSTTY_RESOURCES_DIR", "")
	if got := ghosttyStatus(); got != "detected" {
		t.Fatalf("expected ghostty detected, got %q", got)
	}
}

func TestAccessibilityStatusUsesAgentCheck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf 'trusted\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := accessibilityStatusWithAgentPath(path); got != "trusted" {
		t.Fatalf("expected trusted accessibility status, got %q", got)
	}
}

func TestAccessibilityStatusFallsBackWhenAgentMissing(t *testing.T) {
	got := accessibilityStatusWithAgentPath(filepath.Join(t.TempDir(), "missing-agent"))
	if profile.HostPlatform() == "macos" {
		if got != "manual-check-required" {
			t.Fatalf("expected manual check fallback, got %q", got)
		}
		return
	}
	if got != "not-applicable" {
		t.Fatalf("expected non-macos not-applicable, got %q", got)
	}
}

func TestRunTUIReportsLayoutLoadContext(t *testing.T) {
	err := runTUI([]string{
		"--source", "mock",
		"--mock-events", "fixtures/events.jsonl",
		"--layout", "does-not-exist",
		"--interactive=false",
	})
	if err == nil {
		t.Fatalf("expected layout error")
	}
	if !strings.Contains(err.Error(), `load layout "does-not-exist"`) {
		t.Fatalf("expected layout context, got %q", err.Error())
	}
}

func TestPrintHelpIncludesDailyCommands(t *testing.T) {
	var out bytes.Buffer
	printHelp(&out)
	got := out.String()
	for _, want := range []string{"KeyGhost v0.1", "keyghost select", "keyghost theme select", "keyghost doctor --open-accessibility"} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in help output, got %s", want, got)
		}
	}
}

func TestNewTeaModelCanStartWithDebugEnabled(t *testing.T) {
	p, err := profile.LoadFile("../../profiles/presets/80/profile.json")
	if err != nil {
		t.Fatalf("load profile: %v", err)
	}
	state := tui.NewModel()
	keyCode := 0
	state.Apply(protocol.Event{Version: 1, Type: protocol.TypeKeyDown, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, KeyCode: &keyCode, Label: "A", TimestampMs: 1000})
	model := newTeaModel(state, runtimeView{
		ProfilePath:   "../../profiles/presets/80/profile.json",
		Keyboard:      p.ToLayout(),
		LayoutChoices: []layout.Layout{p.ToLayout()},
		Profile:       &p,
	}, true)
	if !model.Debug {
		t.Fatalf("expected initial debug state")
	}
	if view := model.View(); !strings.Contains(view, "Debug") || !strings.Contains(view, "TimestampMs: 1000") {
		t.Fatalf("expected debug view with timestamp, got %s", view)
	}
}

func TestRenderRuntimeCanIncludeDebugDetails(t *testing.T) {
	p, err := profile.LoadFile("../../profiles/presets/80/profile.json")
	if err != nil {
		t.Fatalf("load profile: %v", err)
	}
	state := tui.NewModel()
	keyCode := 0
	state.Apply(protocol.Event{Version: 1, Type: protocol.TypeKeyDown, Seq: 1, SessionID: "s1", Source: protocol.SourceMock, KeyCode: &keyCode, Label: "A", TimestampMs: 1000})
	out := renderRuntime(state, runtimeView{
		ProfilePath:   "../../profiles/presets/80/profile.json",
		Keyboard:      p.ToLayout(),
		LayoutChoices: []layout.Layout{p.ToLayout()},
		Profile:       &p,
	}, true)
	for _, want := range []string{"Debug", "KeyCode: 0", "TimestampMs: 1000"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in debug runtime output, got %s", want, out)
		}
	}
}

func TestDoctorChecksConfiguredLayoutAndTheme(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	configPath := t.TempDir() + "/config.json"
	if err := os.WriteFile(configPath, []byte(`{
  "layout": "missing-layout",
  "theme": "missing-theme",
  "socket": "/tmp/keyghost-test.sock",
  "source": "mock"
}`), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := runDoctor(&out, []string{"--json", "--config", configPath}); err != nil {
		t.Fatalf("doctor: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "missing-layout") {
		t.Fatalf("expected configured layout failure, got %s", got)
	}
	if !strings.Contains(got, "missing-theme") {
		t.Fatalf("expected configured theme failure, got %s", got)
	}
	if !strings.Contains(got, `"profile":"profile selection required"`) {
		t.Fatalf("expected profile selection status, got %s", got)
	}
	if !strings.Contains(got, `"activeProfile":"missing"`) || !strings.Contains(got, `"profiles":"empty"`) {
		t.Fatalf("expected registry fields in doctor JSON, got %s", got)
	}
	if !strings.Contains(got, `"platform":`) || !strings.Contains(got, `"inputBackend":`) {
		t.Fatalf("expected platform/backend in doctor JSON, got %s", got)
	}
	if !strings.Contains(got, `"profileDetail"`) || !strings.Contains(got, `"errors":["`) {
		t.Fatalf("expected profile detail in doctor JSON, got %s", got)
	}
	if !strings.Contains(got, `"hints":["`) || !strings.Contains(got, "keyghost select") {
		t.Fatalf("expected actionable hints in doctor JSON, got %s", got)
	}
}

func TestDoctorTextPrintsHints(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var out bytes.Buffer
	if err := runDoctor(&out, nil); err != nil {
		t.Fatalf("doctor: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "- hint:") || !strings.Contains(got, "keyghost profile init-defaults") {
		t.Fatalf("expected doctor hints, got %s", got)
	}
}

func TestDoctorReportsStaleSocketHint(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	socketPath := filepath.Join(t.TempDir(), "keyghost.sock")
	if err := os.WriteFile(socketPath, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(configPath, []byte(fmt.Sprintf(`{"socket":%q}`, socketPath)), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := runDoctor(&out, []string{"--json", "--config", configPath}); err != nil {
		t.Fatalf("doctor: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, `"socket":"stale"`) || !strings.Contains(got, "stale socket files") {
		t.Fatalf("expected stale socket status and hint, got %s", got)
	}
}

func TestDoctorReportsActiveSocketHint(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	socketPath := filepath.Join("/tmp", fmt.Sprintf("kg-doctor-active-%d.sock", time.Now().UnixNano()))
	_ = os.Remove(socketPath)
	defer os.Remove(socketPath)
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	configPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(configPath, []byte(fmt.Sprintf(`{"socket":%q}`, socketPath)), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := runDoctor(&out, []string{"--json", "--config", configPath}); err != nil {
		t.Fatalf("doctor: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, `"socket":"active"`) || !strings.Contains(got, "active listener") {
		t.Fatalf("expected active socket status and hint, got %s", got)
	}
}

func TestDoctorProfileEntriesIncludeValidationWarnings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := runProfile(ioDiscard{}, []string{"init-defaults"}); err != nil {
		t.Fatalf("init defaults: %v", err)
	}
	bindingsPath := filepath.Join(home, ".config", "keyghost", "profiles", "NuPhy-Air75-V2", "bindings.json")
	data, err := os.ReadFile(bindingsPath)
	if err != nil {
		t.Fatal(err)
	}
	var bindings profile.BindingsFile
	if err := json.Unmarshal(data, &bindings); err != nil {
		t.Fatal(err)
	}
	binding := bindings.Entries["m0_0"]
	binding.Interactive = true
	binding.Input.Type = "system"
	binding.Input.KeyCode = nil
	bindings.Entries["m0_0"] = binding
	data, err = json.MarshalIndent(bindings, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(bindingsPath, data, 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := runDoctor(&out, []string{"--json"}); err != nil {
		t.Fatalf("doctor: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, `"warnings":["`) || !strings.Contains(got, `interactive but has no keyCode`) {
		t.Fatalf("expected profile entry warnings in doctor JSON, got %s", got)
	}

	out.Reset()
	if err := runDoctor(&out, nil); err != nil {
		t.Fatalf("doctor text: %v", err)
	}
	got = out.String()
	if !strings.Contains(got, "profileEntryWarning: NuPhy-Air75-V2") || !strings.Contains(got, "interactive but has no keyCode") {
		t.Fatalf("expected profile entry warning in doctor text, got %s", got)
	}
}

func TestDoctorCanOpenAccessibilitySettings(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var opened []string
	oldOpenURL := openURL
	openURL = func(raw string) error {
		opened = append(opened, raw)
		return nil
	}
	defer func() { openURL = oldOpenURL }()

	var out bytes.Buffer
	err := runDoctor(&out, []string{"--open-accessibility"})
	if profile.HostPlatform() != "macos" {
		if err == nil {
			t.Fatalf("expected non-macos open accessibility error")
		}
		return
	}
	if err != nil {
		t.Fatalf("doctor: %v", err)
	}
	if len(opened) != 1 || !strings.Contains(opened[0], "Privacy_Accessibility") {
		t.Fatalf("expected Accessibility URL to open, got %#v", opened)
	}
	if !strings.Contains(out.String(), "openedAccessibility: true") {
		t.Fatalf("expected openedAccessibility output, got %s", out.String())
	}
}

func TestDoctorJSONReportsOpenedAccessibility(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	oldOpenURL := openURL
	openURL = func(raw string) error { return nil }
	defer func() { openURL = oldOpenURL }()

	var out bytes.Buffer
	err := runDoctor(&out, []string{"--open-accessibility", "--json"})
	if profile.HostPlatform() != "macos" {
		if err == nil {
			t.Fatalf("expected non-macos open accessibility error")
		}
		return
	}
	if err != nil {
		t.Fatalf("doctor: %v", err)
	}
	if !strings.Contains(out.String(), `"openedAccessibility":true`) {
		t.Fatalf("expected openedAccessibility JSON, got %s", out.String())
	}
}

func TestDoctorManualChecklistText(t *testing.T) {
	var out bytes.Buffer
	if err := runDoctor(&out, []string{"--manual-checklist"}); err != nil {
		t.Fatalf("doctor manual checklist: %v", err)
	}
	got := out.String()
	for _, want := range []string{"manual acceptance checklist", "Ghostty", "heartbeatTimeout", "under 50ms"} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in manual checklist, got %s", want, got)
		}
	}
}

func TestDoctorManualChecklistJSON(t *testing.T) {
	var out bytes.Buffer
	if err := runDoctor(&out, []string{"--manual-checklist", "--json"}); err != nil {
		t.Fatalf("doctor manual checklist JSON: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, `"manualChecks":["`) || !strings.Contains(got, "keyghost-agent") {
		t.Fatalf("expected manualChecks JSON, got %s", got)
	}
}

func TestDoctorAcceptanceReportText(t *testing.T) {
	oldStatus := doctorAccessibilityStatus
	doctorAccessibilityStatus = func() string { return "trusted" }
	defer func() { doctorAccessibilityStatus = oldStatus }()

	var out bytes.Buffer
	if err := runDoctor(&out, []string{"--acceptance-report"}); err != nil {
		t.Fatalf("doctor acceptance report: %v", err)
	}
	got := out.String()
	for _, want := range []string{"KeyGhost v0.1 acceptance report", "automatedCommand: make v01-check", "accessibility: trusted", "manualStatus: ready-for-manual-check", "pendingManualChecks", "v01-real-agent-smoke"} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in acceptance report, got %s", want, got)
		}
	}
	if strings.Contains(got, "doctor --open-accessibility") {
		t.Fatalf("did not expect permission recovery action when trusted, got %s", got)
	}
}

func TestDoctorAcceptanceReportJSON(t *testing.T) {
	oldStatus := doctorAccessibilityStatus
	doctorAccessibilityStatus = func() string { return "trusted" }
	defer func() { doctorAccessibilityStatus = oldStatus }()

	var out bytes.Buffer
	if err := runDoctor(&out, []string{"--acceptance-report", "--json"}); err != nil {
		t.Fatalf("doctor acceptance report JSON: %v", err)
	}
	got := out.String()
	for _, want := range []string{`"automatedCommand":"make v01-check"`, `"automatedStatus":"run-required"`, `"accessibility":"trusted"`, `"manualStatus":"ready-for-manual-check"`, `"pendingManualChecks":[`, `v01-real-agent-smoke`} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in acceptance report JSON, got %s", want, got)
		}
	}
}

func TestDoctorAcceptanceReportJSONBlockedByAccessibility(t *testing.T) {
	oldStatus := doctorAccessibilityStatus
	doctorAccessibilityStatus = func() string { return "untrusted" }
	defer func() { doctorAccessibilityStatus = oldStatus }()

	var out bytes.Buffer
	if err := runDoctor(&out, []string{"--acceptance-report", "--json"}); err != nil {
		t.Fatalf("doctor acceptance report JSON: %v", err)
	}
	got := out.String()
	for _, want := range []string{`"accessibility":"untrusted"`, `"manualStatus":"blocked-by-accessibility"`, `doctor --open-accessibility`} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in blocked acceptance report JSON, got %s", want, got)
		}
	}
}

func TestRunProfileInitWritesUniqueProfileFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	var out bytes.Buffer
	if err := runProfile(&out, []string{"init", "../../docs/nuphy-air75-v2-via3.json"}); err != nil {
		t.Fatalf("profile init: %v", err)
	}
	first := filepath.Join(home, ".config", "keyghost", "profiles", "nuphy-air75-v2-via3")
	if _, err := os.Stat(filepath.Join(first, "profile.json")); err != nil {
		t.Fatalf("expected imported profile path: %v", err)
	}
	for _, name := range []string{"layout.json", "bindings.json", "colors.json", "effects.json"} {
		if _, err := os.Stat(filepath.Join(first, name)); err != nil {
			t.Fatalf("expected split profile file %s: %v", name, err)
		}
	}
	if err := runProfile(&out, []string{"init", "../../docs/nuphy-air75-v2-via3.json"}); err != nil {
		t.Fatalf("profile init second run: %v", err)
	}
	second := filepath.Join(home, ".config", "keyghost", "profiles", "nuphy-air75-v2-via3-1", "profile.json")
	if _, err := os.Stat(second); err != nil {
		t.Fatalf("expected unique second profile path: %v", err)
	}
}



func TestRunProfileThemeSelectsStaticThemeWithoutOverwritingColors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := runProfile(ioDiscard{}, []string{"init-defaults"}); err != nil {
		t.Fatalf("init defaults: %v", err)
	}
	if err := runProfile(ioDiscard{}, []string{"use", "NuPhy-Air75-V2"}); err != nil {
		t.Fatalf("profile use: %v", err)
	}
	if err := runProfileThemeSelect(ioDiscard{}, strings.NewReader("static\ndark\n")); err != nil {
		t.Fatalf("profile theme select: %v", err)
	}
	rawColors, err := os.ReadFile(filepath.Join(home, ".config", "keyghost", "profiles", "NuPhy-Air75-V2", "colors.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawColors), "#1e1e2e") {
		t.Fatalf("theme selection should not overwrite profile colors.json, got %s", string(rawColors))
	}
	rawProfile, err := os.ReadFile(filepath.Join(home, ".config", "keyghost", "profiles", "NuPhy-Air75-V2", "profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawProfile), `"static": "dark"`) {
		t.Fatalf("expected selected static theme in profile.json, got %s", string(rawProfile))
	}
	p, _, err := profile.LoadRuntime("")
	if err != nil {
		t.Fatal(err)
	}
	if p.Colors.Colors.Defaults.Bg != "#1e1e2e" || p.Colors.Colors.Defaults.PressedBg != "#f5c2e7" {
		t.Fatalf("expected dark colors, got %#v", p.Colors.Colors.Defaults)
	}
}

func TestRunProfileThemeSelectWritesStaticAndDynamicSelection(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := runProfile(ioDiscard{}, []string{"init-defaults"}); err != nil {
		t.Fatalf("init defaults: %v", err)
	}
	if err := runProfile(ioDiscard{}, []string{"use", "NuPhy-Air75-V2"}); err != nil {
		t.Fatalf("profile use: %v", err)
	}
	var out bytes.Buffer
	if err := runProfileThemeSelect(&out, strings.NewReader("static\ndark\n")); err != nil {
		t.Fatalf("profile theme select: %v", err)
	}
	if err := runProfileThemeSelect(&out, strings.NewReader("dynamic\nwave\n")); err != nil {
		t.Fatalf("profile theme select dynamic: %v", err)
	}
	p, _, err := profile.LoadRuntime("")
	if err != nil {
		t.Fatal(err)
	}
	if p.Theme.Static != "dark" || p.Theme.Dynamic != "wave" {
		t.Fatalf("expected selected dark/wave theme, got %#v", p.Theme)
	}
	if p.Colors.Colors.Defaults.Bg != "#1e1e2e" || !p.Effects.Effects.Enabled || p.Effects.Effects.Active != "wave" {
		t.Fatalf("expected dark colors and wave effects, got colors=%#v effects=%#v", p.Colors.Colors.Defaults, p.Effects.Effects)
	}
	if !strings.Contains(out.String(), "Theme") || !strings.Contains(out.String(), "Static theme") || !strings.Contains(out.String(), "Dynamic theme") {
		t.Fatalf("expected select prompts, got %s", out.String())
	}
}

func TestRunProfileThemeUsesCustomThemeFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := runProfile(ioDiscard{}, []string{"init-defaults"}); err != nil {
		t.Fatalf("init defaults: %v", err)
	}
	if err := runProfile(ioDiscard{}, []string{"use", "NuPhy-Air75-V2"}); err != nil {
		t.Fatalf("profile use: %v", err)
	}
	staticDir := filepath.Join(home, ".config", "keyghost", "themes", "static")
	dynamicDir := filepath.Join(home, ".config", "keyghost", "themes", "dynamic")
	writeTestFile(t, filepath.Join(staticDir, "custom.json"), `{
		"version": 1,
		"name": "custom",
		"type": "static",
		"colors": {
			"defaults": {"fg":"#ffffff","bg":"#010203","border":"#040506","pressedFg":"#000000","pressedBg":"#070809","pressedBorder":"#0a0b0c"},
			"groups": {},
			"keys": {}
		}
	}`)
	writeTestFile(t, filepath.Join(dynamicDir, "pulse.json"), `{
		"version": 1,
		"name": "pulse",
		"type": "dynamic",
		"effects": {
			"enabled": true,
			"active": "breathing",
			"priority": "pressed-over-effect",
			"presets": {"breathing": {"type":"breathing","speed":1,"colors":["#010203","#040506"]}}
		}
	}`)
	if err := runProfileThemeSelect(ioDiscard{}, strings.NewReader("static\ncustom\n")); err != nil {
		t.Fatalf("profile theme select custom: %v", err)
	}
	if err := runProfileThemeSelect(ioDiscard{}, strings.NewReader("dynamic\npulse\n")); err != nil {
		t.Fatalf("profile theme select pulse: %v", err)
	}
	p, _, err := profile.LoadRuntime("")
	if err != nil {
		t.Fatal(err)
	}
	if p.Colors.Colors.Defaults.Bg != "#010203" || p.Effects.Effects.Active != "breathing" {
		t.Fatalf("expected custom themes to apply, got colors=%#v effects=%#v", p.Colors.Colors.Defaults, p.Effects.Effects)
	}
}

func TestRunProfileThemeRejectsMismatchedThemeMetadata(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := runProfile(ioDiscard{}, []string{"init-defaults"}); err != nil {
		t.Fatalf("init defaults: %v", err)
	}
	if err := runProfile(ioDiscard{}, []string{"use", "NuPhy-Air75-V2"}); err != nil {
		t.Fatalf("profile use: %v", err)
	}
	staticDir := filepath.Join(home, ".config", "keyghost", "themes", "static")
	writeTestFile(t, filepath.Join(staticDir, "bad.json"), `{
		"version": 1,
		"name": "wrong",
		"type": "static",
		"colors": {"defaults": {}, "groups": {}, "keys": {}}
	}`)
	if err := runProfileThemeSelect(ioDiscard{}, strings.NewReader("static\nbad\n")); err == nil {
		t.Fatal("expected mismatched theme metadata to be unavailable")
	}
}

func TestRunProfileEffectUseWritesEffects(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := runProfile(ioDiscard{}, []string{"init-defaults"}); err != nil {
		t.Fatalf("init defaults: %v", err)
	}
	if err := runProfile(ioDiscard{}, []string{"use", "NuPhy-Air75-V2"}); err != nil {
		t.Fatalf("profile use: %v", err)
	}
	var out bytes.Buffer
	if err := runProfile(&out, []string{"effect", "list"}); err != nil {
		t.Fatalf("profile effect list: %v", err)
	}
	for _, want := range []string{"static", "reactive", "breathing", "wave", "rainbow"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("expected %s effect in list, got %s", want, out.String())
		}
	}
	if err := runProfile(ioDiscard{}, []string{"effect", "use", "static"}); err != nil {
		t.Fatalf("profile effect use: %v", err)
	}
	p, _, err := profile.LoadRuntime("")
	if err != nil {
		t.Fatal(err)
	}
	if p.Effects.Effects.Enabled || p.Effects.Effects.Active != "static" {
		t.Fatalf("expected static disabled effects, got %#v", p.Effects.Effects)
	}
	if err := runProfile(ioDiscard{}, []string{"effect", "use", "reactive"}); err != nil {
		t.Fatalf("profile effect use reactive: %v", err)
	}
	p, _, err = profile.LoadRuntime("")
	if err != nil {
		t.Fatal(err)
	}
	if !p.Effects.Effects.Enabled || p.Effects.Effects.Active != "reactive" || p.Effects.Effects.Presets["reactive"] == nil {
		t.Fatalf("expected reactive enabled effects, got %#v", p.Effects.Effects)
	}
	if err := runProfile(ioDiscard{}, []string{"effect", "use", "wave"}); err != nil {
		t.Fatalf("profile effect use wave: %v", err)
	}
	p, _, err = profile.LoadRuntime("")
	if err != nil {
		t.Fatal(err)
	}
	if !p.Effects.Effects.Enabled || p.Effects.Effects.Active != "wave" || p.Effects.Effects.Presets["wave"] == nil {
		t.Fatalf("expected wave enabled effects, got %#v", p.Effects.Effects)
	}
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) { return len(p), nil }

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
