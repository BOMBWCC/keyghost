package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"

	"strconv"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"keyghost/internal/config"
	"keyghost/internal/layout"
	"keyghost/internal/profile"
	"keyghost/internal/protocol"
	kgSocket "keyghost/internal/socket"
	"keyghost/internal/theme"
	"keyghost/internal/tui"
)

var osExecutable = os.Executable

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "keyghost:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return runTUI([]string{})
	}
	if args[0] == "help" || args[0] == "-help" || args[0] == "--help" || args[0] == "-h" {
		printHelp(os.Stdout)
		return nil
	}
	if strings.HasPrefix(args[0], "-") {
		return runTUI(args)
	}
	switch args[0] {
	case "tui":
		return runTUI(args[1:])
	case "init":
		return runInit(os.Stdout)
	case "select":
		if err := runProfileSelect(os.Stdout, os.Stdin); err != nil {
			return err
		}
		return runTUI([]string{})
	case "theme":
		return runTheme(os.Stdout, args[1:])
	case "profile":
		return runProfile(os.Stdout, args[1:])
	case "keycodes":
		return runKeycodes(os.Stdout)
	case "doctor":
		return runDoctor(os.Stdout, args[1:])
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func printHelp(out io.Writer) {
	fmt.Fprint(out, `KeyGhost v0.1

Usage:
  keyghost                         Start KeyGhost with the active profile
  keyghost select                  Select a profile, then start
  keyghost theme select            Select default/static/dynamic theme
  keyghost doctor                  Check permissions, profile, socket, Agent
  keyghost help                    Show this help

Setup:
  keyghost init                    Create default config, profiles, themes
  keyghost profile init-defaults   Create editable default profiles

Profile:
  keyghost profile list            List profiles
  keyghost profile use <folder>    Switch profile directly
  keyghost profile validate        Validate current profile
  keyghost profile init <json>     Import a VIA JSON layout
  keyghost profile effect list     List available effect presets
  keyghost profile effect use <name>  Apply an effect preset

Permission:
  keyghost doctor --open-accessibility
                                   Open Accessibility settings manually
  keyghost doctor --json           Show checks in JSON format
  keyghost doctor --manual-checklist
                                   Print manual acceptance checklist
  keyghost doctor --acceptance-report
                                   Print v0.1 acceptance report

Debug and development:
  keyghost --debug                 Interactive TUI with debug panel
  keyghost --show-key-ids          Render physical key ids
  keyghost --show-matrix           Render matrix coordinates
  keyghost keycodes                Show common macOS keyCode examples
  keyghost tui --source mock --mock-events <jsonl> --interactive=false

Config:
  ~/.config/keyghost/active-profile
  ~/.config/keyghost/profiles/
  ~/.config/keyghost/themes/static/
  ~/.config/keyghost/themes/dynamic/
`)
}

func runTUI(args []string) error {
	fs := flag.NewFlagSet("tui", flag.ContinueOnError)
	configPath := fs.String("config", "", "config file path")
	source := fs.String("source", "socket", "event source: socket or mock")
	mockEvents := fs.String("mock-events", "", "mock JSON Lines event file")
	socketPath := fs.String("socket", "", "Unix socket path")
	agentPath := fs.String("agent", "", "Swift Agent executable path")
	layoutName := fs.String("layout", "", "layout name or path")
	layoutNames := fs.String("layouts", "", "comma-separated layout names or paths for TUI cycling")
	themeName := fs.String("theme", "", "theme name or path")
	profilePath := fs.String("profile", "", "profile JSON path")
	showKeyIDs := fs.Bool("show-key-ids", false, "render physical key ids instead of labels")
	showMatrix := fs.Bool("show-matrix", false, "render matrix coordinates instead of labels")
	interactive := fs.Bool("interactive", true, "run Bubble Tea interactive TUI")
	maxRuntimeMS := fs.Int("max-runtime-ms", 0, "stop non-interactive socket mode after this many milliseconds")
	debug := fs.Bool("debug", false, "start interactive TUI with debug panel visible")
	if err := fs.Parse(args); err != nil {
		return err
	}

	fileConfig, err := loadConfig(*configPath)
	if err != nil {
		return err
	}
	flagConfig := config.Config{}
	if flagWasSet(fs, "source") {
		flagConfig.Source = *source
	}
	if flagWasSet(fs, "socket") {
		flagConfig.Socket = *socketPath
	}
	if flagWasSet(fs, "layout") {
		flagConfig.Layout = *layoutName
	}
	if flagWasSet(fs, "theme") {
		flagConfig.Theme = *themeName
	}
	if flagWasSet(fs, "profile") {
		flagConfig.Profile = *profilePath
	}
	cfg := config.Resolve(config.Defaults(), fileConfig, configFromEnv(), flagConfig)
	useLegacy := flagWasSet(fs, "layout") || flagWasSet(fs, "theme") || flagWasSet(fs, "layouts")
	if cfg.Profile == "" && !useLegacy {
		if _, _, err := profile.LoadRuntime(""); errors.Is(err, profile.ErrSelectRequired) {
			if !*interactive {
				return fmt.Errorf("profile selection required; run keyghost select or keyghost profile init-defaults")
			}
			if err := runProfileSelect(os.Stdout, os.Stdin); err != nil {
				return err
			}
		} else if err != nil {
			return fmt.Errorf("%w; run keyghost select or keyghost profile validate", err)
		}
	}
	runtime, err := loadRuntimeView(cfg, *layoutNames, useLegacy)
	if err != nil {
		return err
	}
	runtime.RenderOptions.ShowKeyIDs = *showKeyIDs
	runtime.RenderOptions.ShowMatrix = *showMatrix

	model := tui.NewModel()
	switch cfg.Source {
	case "mock":
		if *mockEvents == "" {
			return fmt.Errorf("--mock-events is required for mock source")
		}
		return runMock(*mockEvents, model, runtime, *interactive, *debug)
	case "socket":
		return runSocket(cfg.Socket, *agentPath, model, runtime, *interactive, time.Duration(*maxRuntimeMS)*time.Millisecond, *debug)
	default:
		return fmt.Errorf("unsupported source %q", cfg.Source)
	}
}

type runtimeView struct {
	LayoutName    string
	ThemeName     string
	ProfilePath   string
	Keyboard      layout.Layout
	LayoutChoices []layout.Layout
	Theme         theme.Theme
	Profile       *profile.Profile
	RenderOptions tui.RenderOptions
}

func loadRuntimeView(cfg config.Config, layoutNames string, useLegacy bool) (runtimeView, error) {
	if !useLegacy || cfg.Profile != "" {
		p, path, err := profile.LoadRuntime(cfg.Profile)
		if err != nil {
			return runtimeView{}, fmt.Errorf("load profile %q: %w", cfg.Profile, err)
		}
		return runtimeView{ProfilePath: path, Keyboard: p.ToLayout(), LayoutChoices: []layout.Layout{p.ToLayout()}, Profile: &p}, nil
	}
	keyboard, err := loadLayout(cfg.Layout)
	if err != nil {
		return runtimeView{}, fmt.Errorf("load layout %q: %w", cfg.Layout, err)
	}
	layoutChoices, err := loadLayoutChoices(cfg.Layout, layoutNames)
	if err != nil {
		return runtimeView{}, err
	}
	uiTheme, err := loadTheme(cfg.Theme)
	if err != nil {
		return runtimeView{}, fmt.Errorf("load theme %q: %w", cfg.Theme, err)
	}
	return runtimeView{LayoutName: cfg.Layout, ThemeName: cfg.Theme, Keyboard: keyboard, LayoutChoices: layoutChoices, Theme: uiTheme}, nil
}

func runMock(path string, model *tui.Model, runtime runtimeView, interactive bool, debug bool) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open mock events %q: %w", path, err)
	}
	defer file.Close()

	events, err := protocol.ReadJSONLines(file)
	if err != nil {
		return fmt.Errorf("read mock events %q: %w", path, err)
	}
	for _, ev := range events {
		model.Apply(ev)
	}
	if interactive {
		_, err := tea.NewProgram(newTeaModel(model, runtime, debug)).Run()
		return err
	}
	fmt.Print(renderRuntime(model, runtime, debug))
	return nil
}

func runSocket(path, agentPath string, model *tui.Model, runtime runtimeView, interactive bool, maxRuntime time.Duration, debug bool) error {
	server := kgSocket.NewServer(path)
	ln, err := server.Listen()
	if err != nil {
		return fmt.Errorf("listen on socket %q: %w", path, err)
	}
	defer os.Remove(path)
	defer ln.Close()

	var agent *runningAgent
	if agentPath != "-" {
		var err error
		agentCmd, err := agentCommand(agentPath, path)
		if err != nil {
			return fmt.Errorf("prepare agent command: %w", err)
		}
		agent, err = startRunningAgent(agentCmd)
		if err != nil {
			return fmt.Errorf("start agent: %w", err)
		}
	}

	conn, err := acceptWithTimeout(ln, 10*time.Second, agent)
	if err != nil {
		_ = stopRunningAgent(agent, 2*time.Second)
		return err
	}
	defer conn.Close()
	defer func() {
		_ = stopRunningAgent(agent, 2*time.Second)
	}()

	events := make(chan protocol.Event)
	done := make(chan error, 1)
	go kgSocket.ReadEvents(conn, events, done)

	if interactive {
		return runSocketInteractive(events, done, model, runtime, debug)
	}

	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	var maxRuntimeC <-chan time.Time
	var maxRuntimeTimer *time.Timer
	if maxRuntime > 0 {
		maxRuntimeTimer = time.NewTimer(maxRuntime)
		maxRuntimeC = maxRuntimeTimer.C
		defer maxRuntimeTimer.Stop()
	}

	for {
		select {
		case ev := <-events:
			model.Apply(ev)
			fmt.Print(renderRuntime(model, runtime, debug))
		case err := <-done:
			if err != nil {
				return err
			}
			model.Disconnect("socketEOF")
			fmt.Print(renderRuntime(model, runtime, debug))
			return nil
		case <-ticker.C:
			model.CheckHeartbeatTimeout(time.Now().UnixMilli())
			if model.Status() == tui.StatusDisconnected {
				fmt.Print(renderRuntime(model, runtime, debug))
				return nil
			}
		case <-maxRuntimeC:
			model.Disconnect("maxRuntime")
			fmt.Print(renderRuntime(model, runtime, debug))
			return nil
		}
	}
}

func agentCommand(agentPath, socketPath string) (*exec.Cmd, error) {
	return agentCommandWithBuiltPath(agentPath, socketPath, filepath.Join("agent-macos", ".build", "debug", "keyghost-agent"))
}

func agentCommandWithBuiltPath(agentPath, socketPath, builtPath string) (*exec.Cmd, error) {
	if agentPath != "" {
		return exec.Command(agentPath, "--socket", socketPath), nil
	}
	for _, candidate := range agentBinaryCandidates(builtPath) {
		if _, err := os.Stat(candidate); err == nil {
			return exec.Command(candidate, "--socket", socketPath), nil
		}
	}
	if packagePath := agentPackagePath(); packagePath != "" {
		return exec.Command("swift", "run", "--package-path", packagePath, "keyghost-agent", "--socket", socketPath), nil
	}
	if _, err := exec.LookPath("swift"); err != nil {
		return nil, fmt.Errorf("swift not found; build agent manually and pass --agent, or install Swift")
	}
	return exec.Command("swift", "run", "--package-path", "agent-macos", "keyghost-agent", "--socket", socketPath), nil
}

func agentBinaryCandidates(builtPath string) []string {
	candidates := []string{builtPath}
	if exe, err := osExecutable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "keyghost-agent"),
			filepath.Join(exeDir, "agent-macos", ".build", "debug", "keyghost-agent"),
			filepath.Join(exeDir, "..", "agent-macos", ".build", "debug", "keyghost-agent"),
		)
	}
	return dedupeStrings(candidates)
}

func agentPackagePath() string {
	candidates := []string{"agent-macos"}
	if exe, err := osExecutable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "agent-macos"),
			filepath.Join(exeDir, "..", "agent-macos"),
		)
	}
	for _, candidate := range dedupeStrings(candidates) {
		if _, err := os.Stat(filepath.Join(candidate, "Package.swift")); err == nil {
			return candidate
		}
	}
	return ""
}

type runningAgent struct {
	cmd    *exec.Cmd
	done   chan struct{}
	mu     sync.Mutex
	err    error
	stderr *bytes.Buffer
}

func startRunningAgent(cmd *exec.Cmd) (*runningAgent, error) {
	stderr := &bytes.Buffer{}
	cmd.Stdout = os.Stderr
	cmd.Stderr = io.MultiWriter(os.Stderr, stderr)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	agent := &runningAgent{cmd: cmd, done: make(chan struct{}), stderr: stderr}
	go func() {
		err := cmd.Wait()
		agent.mu.Lock()
		agent.err = err
		agent.mu.Unlock()
		close(agent.done)
	}()
	return agent, nil
}

func stopRunningAgent(agent *runningAgent, timeout time.Duration) error {
	if agent == nil {
		return nil
	}
	return stopAgentProcessWithDone(agent.cmd, agent.done, timeout)
}

func (a *runningAgent) waitErr() error {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.err
}

func stopAgentProcess(cmd *exec.Cmd, timeout time.Duration) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	return stopAgentProcessWithDone(cmd, done, timeout)
}

func stopAgentProcessWithDone(cmd *exec.Cmd, done <-chan struct{}, timeout time.Duration) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	_ = cmd.Process.Signal(os.Interrupt)
	select {
	case <-done:
		return nil
	case <-time.After(timeout):
		_ = cmd.Process.Kill()
		select {
		case <-done:
			return nil
		case <-time.After(timeout):
			return fmt.Errorf("timed out waiting for agent process to exit after kill")
		}
	}
}

func runSocketInteractive(events <-chan protocol.Event, done <-chan error, model *tui.Model, runtime runtimeView, debug bool) error {
	program := tea.NewProgram(newTeaModel(model, runtime, debug))
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case ev := <-events:
				program.Send(tui.EventMsg{Event: ev})
			case err := <-done:
				if err != nil {
					program.Send(tui.ErrorMsg{Err: err})
				} else {
					program.Send(tui.DisconnectMsg{Reason: "socketEOF"})
				}
				return
			case <-ticker.C:
				nowMs := time.Now().UnixMilli()
				program.Send(tui.HeartbeatTimeoutMsg{NowMs: nowMs})
				program.Send(tui.FrameMsg{NowMs: nowMs})
			}
		}
	}()
	_, err := program.Run()
	return err
}

func newTeaModel(model *tui.Model, runtime runtimeView, debug bool) tui.TeaModel {
	teaModel := tui.NewTeaModel(model, runtime.Keyboard)
	teaModel.Layouts = runtime.LayoutChoices
	teaModel.Debug = debug
	if runtime.Profile != nil {
		teaModel.Profile = runtime.Profile
		teaModel.RenderOptions = runtime.RenderOptions
		return teaModel
	}
	teaModel.Theme = &runtime.Theme
	return teaModel
}

func renderRuntime(model *tui.Model, runtime runtimeView, debug bool) string {
	var out string
	if runtime.Profile != nil {
		options := runtime.RenderOptions
		options.FrameMs = time.Now().UnixMilli()
		out = tui.RenderProfileWithOptions(model, *runtime.Profile, options)
	} else {
		out = tui.RenderLayoutWithTheme(model, runtime.Keyboard, runtime.Theme)
	}
	if debug {
		out += tui.RenderDebug(model)
	}
	return out
}

func configFromEnv() config.Config {
	return config.Config{
		Layout:  os.Getenv("KEYGHOST_LAYOUT"),
		Theme:   os.Getenv("KEYGHOST_THEME"),
		Profile: os.Getenv("KEYGHOST_PROFILE"),
		Socket:  os.Getenv("KEYGHOST_SOCKET"),
		Source:  os.Getenv("KEYGHOST_SOURCE"),
	}
}

func flagWasSet(fs *flag.FlagSet, name string) bool {
	wasSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			wasSet = true
		}
	})
	return wasSet
}

func loadConfig(path string) (config.Config, error) {
	if path == "" {
		defaultPath, err := defaultConfigPath()
		if err != nil {
			return config.Config{}, err
		}
		path = defaultPath
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return config.Config{}, nil
		}
		return config.Config{}, err
	}
	return config.LoadFile(path)
}

func defaultConfigPath() (string, error) {
	root, err := defaultConfigRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "config.json"), nil
}

func loadLayout(nameOrPath string) (layout.Layout, error) {
	return layout.LoadFile(resolveLayoutPath(nameOrPath))
}

func loadLayoutChoices(defaultLayout, names string) ([]layout.Layout, error) {
	if strings.TrimSpace(names) == "" {
		loaded, err := loadLayout(defaultLayout)
		if err != nil {
			return nil, fmt.Errorf("load layout %q: %w", defaultLayout, err)
		}
		return []layout.Layout{loaded}, nil
	}
	var choices []layout.Layout
	for _, name := range strings.Split(names, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		loaded, err := loadLayout(name)
		if err != nil {
			return nil, fmt.Errorf("load layout %q: %w", name, err)
		}
		choices = append(choices, loaded)
	}
	if len(choices) == 0 {
		return nil, fmt.Errorf("--layouts did not include any layouts")
	}
	return choices, nil
}

func loadTheme(nameOrPath string) (theme.Theme, error) {
	path := nameOrPath
	if _, err := os.Stat(path); err != nil {
		path = "themes/" + nameOrPath + ".json"
	}
	return theme.LoadFile(path)
}

func resolveLayoutPath(nameOrPath string) string {
	if _, err := os.Stat(nameOrPath); err == nil {
		return nameOrPath
	}
	return "layouts/" + nameOrPath + ".json"
}

func runInit(out io.Writer) error {
	root, err := defaultConfigRoot()
	if err != nil {
		return err
	}
	for _, dir := range []string{
		root,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := writeIfMissing(filepath.Join(root, "config.json"), []byte(`{
  "socket": "/tmp/keyghost.sock",
  "source": "socket"
}
`)); err != nil {
		return err
	}
	if _, err := profile.InitDefaultProfiles(false); err != nil {
		return err
	}
	if _, err := profile.InitDefaultThemes(false); err != nil {
		return err
	}
	fmt.Fprintf(out, "initialized %s\n", root)
	return nil
}

func runProfile(out io.Writer, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("profile subcommand is required")
	}
	switch args[0] {
	case "init":
		if len(args) != 2 {
			return fmt.Errorf("usage: keyghost profile init <json>")
		}
		folder, path, err := profile.CreateImportedProfile(args[1])
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "created profile %s in %s\n", folder, filepath.Dir(path))
		fmt.Fprintf(out, "run: keyghost profile use %s\n", folder)
		return nil
	case "init-defaults":
		return runProfileInitDefaults(out, args[1:])
	case "list":
		return runProfileList(out, args[1:])
	case "select":
		if len(args) != 1 {
			return fmt.Errorf("usage: keyghost profile select")
		}
		return runProfileSelect(out, os.Stdin)
	case "use":
		return runProfileUse(out, args[1:])
	case "validate":
		return runProfileValidate(out, args[1:])
	case "effect":
		return runProfileEffect(out, args[1:])
	default:
		return fmt.Errorf("unknown profile subcommand %q", args[0])
	}
}

func runTheme(out io.Writer, args []string) error {
	if len(args) != 1 || args[0] != "select" {
		return fmt.Errorf("usage: keyghost theme select")
	}
	return runProfileThemeSelect(out, os.Stdin)
}

func runProfileValidate(out io.Writer, args []string) error {
	fs := flag.NewFlagSet("profile validate", flag.ContinueOnError)
	profilePath := fs.String("profile", "", "profile JSON path")
	name := fs.String("name", "", "profile folder name")
	jsonOut := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *profilePath != "" && *name != "" {
		return fmt.Errorf("--profile and --name cannot be used together")
	}
	path := *profilePath
	if *name != "" {
		var err error
		path, err = profile.ProfilePath(*name)
		if err != nil {
			return err
		}
	}
	if path == "" {
		_, loadedPath, err := loadCommandProfile("")
		if err != nil {
			return err
		}
		path = loadedPath
	}
	report := profile.ValidateFile(path)
	if *jsonOut {
		data, err := json.Marshal(report)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, string(data))
	} else {
		fmt.Fprintf(out, "profile: %s\n", path)
		if report.OK() {
			fmt.Fprintln(out, "status: ok")
		} else {
			fmt.Fprintln(out, "status: error")
		}
		for _, errText := range report.Errors {
			fmt.Fprintf(out, "error: %s\n", errText)
		}
		for _, warning := range report.Warnings {
			fmt.Fprintf(out, "warning: %s\n", warning)
		}
	}
	if !report.OK() {
		return fmt.Errorf("profile validation failed")
	}
	return nil
}

func runProfileInitDefaults(out io.Writer, args []string) error {
	fs := flag.NewFlagSet("profile init-defaults", flag.ContinueOnError)
	force := fs.Bool("force", false, "overwrite existing default profile folders")
	if err := fs.Parse(args); err != nil {
		return err
	}
	written, err := profile.InitDefaultProfiles(*force)
	if err != nil {
		return err
	}
	themeWritten, err := profile.InitDefaultThemes(*force)
	if err != nil {
		return err
	}
	if len(written) == 0 && len(themeWritten) == 0 {
		fmt.Fprintln(out, "default profiles and themes already exist")
		return nil
	}
	for _, folder := range written {
		fmt.Fprintf(out, "created %s\n", folder)
	}
	for _, file := range themeWritten {
		fmt.Fprintf(out, "created theme %s\n", file)
	}
	return nil
}

func runProfileList(out io.Writer, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("usage: keyghost profile list")
	}
	entries, err := profile.ListProfiles()
	if err != nil {
		return err
	}
	active, _ := profile.ReadActiveProfile()
	if len(entries) == 0 {
		fmt.Fprintln(out, "no profiles found")
		fmt.Fprintln(out, "run: keyghost profile init-defaults")
		return nil
	}
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ACTIVE\tFOLDER\tNAME\tSTATUS")
	for _, entry := range entries {
		marker := ""
		if entry.Folder == active {
			marker = "*"
		}
		status := "ok"
		if !entry.Valid {
			status = "invalid: " + entry.Error
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", marker, entry.Folder, entry.Name, status)
	}
	return tw.Flush()
}

func runProfileUse(out io.Writer, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: keyghost profile use <folder>")
	}
	path, err := profile.ProfilePath(args[0])
	if err != nil {
		return err
	}
	if _, err := profile.LoadFile(path); err != nil {
		return fmt.Errorf("profile %q is invalid: %w", args[0], err)
	}
	if err := profile.SetActiveProfile(args[0]); err != nil {
		return err
	}
	fmt.Fprintf(out, "active profile: %s\n", args[0])
	return nil
}

func runProfileSelect(out io.Writer, in io.Reader) error {
	entries, err := profile.ListProfiles()
	if err != nil {
		return err
	}
	active, _ := profile.ReadActiveProfile()
	valid := []profile.ProfileEntry{}
	defaultChoice := 1
	fmt.Fprintln(out, "Select profile")
	for _, entry := range entries {
		if entry.Valid {
			valid = append(valid, entry)
			marker := " "
			if entry.Folder == active {
				marker = "*"
				defaultChoice = len(valid)
			}
			fmt.Fprintf(out, "%s %d) %s\t%s\n", marker, len(valid), entry.Folder, entry.Name)
			continue
		}
		fmt.Fprintf(out, "-  %s\tinvalid: %s\n", entry.Folder, entry.Error)
	}
	if len(valid) == 0 {
		fmt.Fprintln(out, "no profiles found")
		fmt.Fprintln(out, "run: keyghost profile init-defaults")
		return profile.ErrSelectRequired
	}
	fmt.Fprintf(out, "Choice [%d]: ", defaultChoice)
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	line = strings.TrimSpace(line)
	choice := defaultChoice
	if line != "" {
		if n, err := strconv.Atoi(line); err == nil {
			if n < 1 || n > len(valid) {
				return fmt.Errorf("invalid profile selection %q", line)
			}
			choice = n
		} else {
			found := 0
			for i, entry := range valid {
				if entry.Folder == line {
					found = i + 1
					break
				}
			}
			if found == 0 {
				return fmt.Errorf("invalid profile selection %q", line)
			}
			choice = found
		}
	}
	selected := valid[choice-1].Folder
	if err := profile.SetActiveProfile(selected); err != nil {
		return err
	}
	fmt.Fprintf(out, "active profile: %s\n", selected)
	return nil
}

func runKeycodes(out io.Writer) error {
	rows := []struct {
		Code    string
		KeyCode int
		Label   string
	}{
		{"Escape", 53, "Esc"},
		{"Tab", 48, "Tab"},
		{"CapsLock", 57, "Caps"},
		{"Enter", 36, "Return"},
		{"Space", 49, "Space"},
		{"Backspace", 51, "Backspace"},
		{"ArrowLeft", 123, "Left"},
		{"ArrowRight", 124, "Right"},
		{"ArrowDown", 125, "Down"},
		{"ArrowUp", 126, "Up"},
		{"ShiftLeft", 56, "Shift"},
		{"ShiftRight", 60, "Shift"},
		{"ControlLeft", 59, "Ctrl"},
		{"ControlRight", 62, "Ctrl"},
		{"AltLeft", 58, "Option"},
		{"AltRight", 61, "Option"},
		{"MetaLeft", 55, "Command"},
		{"MetaRight", 54, "Command"},
		{"KeyA", 0, "A"},
		{"KeyB", 11, "B"},
		{"KeyC", 8, "C"},
		{"KeyD", 2, "D"},
		{"KeyE", 14, "E"},
		{"KeyQ", 12, "Q"},
		{"KeyW", 13, "W"},
	}
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "CODE\tKEYCODE\tLABEL")
	for _, row := range rows {
		fmt.Fprintf(tw, "%s\t%d\t%s\n", row.Code, row.KeyCode, row.Label)
	}
	return tw.Flush()
}


func runProfileThemeSelect(out io.Writer, in io.Reader) error {
	p, path, err := loadCommandProfile("")
	if err != nil {
		return err
	}
	reader := bufio.NewReader(in)
	mode, err := promptThemeMode(out, reader)
	if err != nil {
		return err
	}
	switch mode {
	case "default":
		p.Theme.Static = ""
		p.Theme.Dynamic = ""
	case "static":
		staticThemes, err := profile.ListStaticThemes()
		if err != nil {
			return err
		}
		choice, err := promptThemeChoice(out, reader, "Static theme", nonDefaultThemes(staticThemes), p.Theme.Static)
		if err != nil {
			return err
		}
		p.Theme.Static = storedThemeChoice(choice)
	case "dynamic":
		dynamicThemes, err := profile.ListDynamicThemes()
		if err != nil {
			return err
		}
		choice, err := promptThemeChoice(out, reader, "Dynamic theme", nonDefaultThemes(dynamicThemes), p.Theme.Dynamic)
		if err != nil {
			return err
		}
		p.Theme.Dynamic = storedThemeChoice(choice)
	default:
		return fmt.Errorf("unsupported theme mode %q", mode)
	}
	if err := writeProfileMetadataWithBackup(path, p); err != nil {
		return err
	}
	fmt.Fprintf(out, "theme static=%s dynamic=%s written to %s\n", displayThemeChoice(p.Theme.Static), displayThemeChoice(p.Theme.Dynamic), path)
	return nil
}

func promptThemeMode(out io.Writer, in *bufio.Reader) (string, error) {
	entries := []string{"default", "static", "dynamic"}
	fmt.Fprintln(out, "Theme")
	for i, entry := range entries {
		fmt.Fprintf(out, "  %d) %s\n", i+1, entry)
	}
	fmt.Fprint(out, "Choice [1]: ")
	line, err := in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return "default", nil
	}
	if n, err := strconv.Atoi(line); err == nil {
		if n < 1 || n > len(entries) {
			return "", fmt.Errorf("invalid theme selection %q", line)
		}
		return entries[n-1], nil
	}
	line = normalizeThemeChoice(line)
	for _, entry := range entries {
		if line == entry {
			return entry, nil
		}
	}
	return "", fmt.Errorf("invalid theme selection %q", line)
}

func nonDefaultThemes(entries []profile.ThemeEntry) []profile.ThemeEntry {
	out := make([]profile.ThemeEntry, 0, len(entries))
	for _, entry := range entries {
		if normalizeThemeChoice(entry.Name) != "default" {
			out = append(out, entry)
		}
	}
	return out
}

func promptThemeChoice(out io.Writer, in *bufio.Reader, title string, entries []profile.ThemeEntry, active string) (string, error) {
	if len(entries) == 0 {
		return "", fmt.Errorf("no %s entries found", strings.ToLower(title))
	}
	active = normalizeThemeChoice(active)
	page := 0
	const pageSize = 9
	for {
		start := page * pageSize
		if start >= len(entries) {
			start = 0
			page = 0
		}
		end := start + pageSize
		if end > len(entries) {
			end = len(entries)
		}
		fmt.Fprintf(out, "%s", title)
		if len(entries) > pageSize {
			fmt.Fprintf(out, " page %d/%d", page+1, (len(entries)+pageSize-1)/pageSize)
		}
		fmt.Fprintln(out)
		defaultChoice := 1
		for i, entry := range entries[start:end] {
			marker := " "
			if normalizeThemeChoice(entry.Name) == active {
				marker = "*"
				defaultChoice = i + 1
			}
			fmt.Fprintf(out, "%s %d) %s\n", marker, i+1, entry.Name)
		}
		prompt := fmt.Sprintf("Choice [%d]", defaultChoice)
		if len(entries) > pageSize {
			prompt += " (n/p for page)"
		}
		fmt.Fprintf(out, "%s: ", prompt)
		line, err := in.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			return entries[start+defaultChoice-1].Name, nil
		}
		switch normalizeThemeChoice(line) {
		case "n", "next":
			if end < len(entries) {
				page++
			}
			continue
		case "p", "prev", "previous":
			if page > 0 {
				page--
			}
			continue
		}
		if n, err := strconv.Atoi(line); err == nil {
			if n < 1 || n > end-start {
				return "", fmt.Errorf("invalid theme selection %q", line)
			}
			return entries[start+n-1].Name, nil
		}
		for _, entry := range entries {
			if normalizeThemeChoice(entry.Name) == normalizeThemeChoice(line) {
				return entry.Name, nil
			}
		}
		return "", fmt.Errorf("invalid theme selection %q", line)
	}
}

func runProfileEffect(out io.Writer, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: keyghost profile effect list|use <name>")
	}
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return fmt.Errorf("usage: keyghost profile effect list")
		}
		for _, name := range profile.EffectPresetNames() {
			fmt.Fprintln(out, name)
		}
		return nil
	case "use":
		if len(args) != 2 {
			return fmt.Errorf("usage: keyghost profile effect use <name>")
		}
		effects, ok := profile.EffectPreset(args[1])
		if !ok {
			return fmt.Errorf("unknown effect preset %q", args[1])
		}
		p, path, err := loadCommandProfile("")
		if err != nil {
			return err
		}
		p.Effects.Effects = effects
		effectsPath := filepath.Join(filepath.Dir(path), p.Files.Effects)
		if err := writeJSONWithBackup(effectsPath, p.Effects); err != nil {
			return err
		}
		fmt.Fprintf(out, "effect %s written to %s\n", args[1], effectsPath)
		return nil
	default:
		return fmt.Errorf("unknown profile effect subcommand %q", args[0])
	}
}

func loadCommandProfile(path string) (profile.Profile, string, error) {
	if path == "" {
		path = os.Getenv("KEYGHOST_PROFILE")
	}
	if path != "" {
		loaded, err := profile.LoadFile(path)
		return loaded, path, err
	}
	loaded, path, err := profile.LoadRuntime("")
	return loaded, path, err
}



func writeJSONWithBackup(path string, value any) error {
	if existing, err := os.ReadFile(path); err == nil {
		if err := os.WriteFile(path+".bak", existing, 0o644); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func writeProfileMetadataWithBackup(path string, p profile.Profile) error {
	p.Matrix = profile.Matrix{}
	p.Layout = profile.LayoutSpec{}
	p.Bindings = profile.BindingsFile{}
	p.Colors = profile.ColorsFile{}
	p.Effects = profile.EffectsFile{}
	return writeJSONWithBackup(path, p)
}

func normalizeThemeChoice(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return "default"
	}
	return name
}

func storedThemeChoice(name string) string {
	if normalizeThemeChoice(name) == "default" {
		return ""
	}
	return normalizeThemeChoice(name)
}

func displayThemeChoice(name string) string {
	return normalizeThemeChoice(name)
}

func writeIfMissing(path string, data []byte) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func defaultConfigRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "keyghost"), nil
}

func runDoctor(out io.Writer, args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	jsonOut := fs.Bool("json", false, "print JSON")
	configPath := fs.String("config", "", "config file path")
	openAccessibility := fs.Bool("open-accessibility", false, "open macOS Accessibility settings")
	manualChecklist := fs.Bool("manual-checklist", false, "print v0.1 manual acceptance checklist")
	acceptanceReport := fs.Bool("acceptance-report", false, "print v0.1 acceptance report")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *manualChecklist {
		return runDoctorManualChecklist(out, *jsonOut)
	}
	if *acceptanceReport {
		return runDoctorAcceptanceReport(out, *jsonOut)
	}

	fileConfig, err := loadConfig(*configPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	cfg := config.Resolve(config.Defaults(), fileConfig, configFromEnv(), config.Config{})
	openedAccessibility := false
	if *openAccessibility {
		if err := openAccessibilitySettings(); err != nil {
			return err
		}
		openedAccessibility = true
	}

	checks := map[string]string{
		"macOS":         "ok",
		"platform":      profile.HostPlatform(),
		"inputBackend":  profile.HostInputBackend(),
		"ghostty":       ghosttyStatus(),
		"accessibility": accessibilityStatus(),
		"agent":         fileStatus("agent-macos/Package.swift"),
		"socket":        checkSocketPath(cfg.Socket),
		"config":        configStatus(fileConfig),
		"profile":       checkProfile(cfg.Profile),
		"activeProfile": checkActiveProfile(),
		"profiles":      checkProfilesDir(),
		"layout":        checkLayout(cfg.Layout),
		"theme":         checkTheme(cfg.Theme),
	}
	profileDetails := doctorProfileDetails(cfg.Profile)
	hints := doctorHints(checks)
	if *jsonOut {
		result := struct {
			MacOS               string              `json:"macOS"`
			Platform            string              `json:"platform"`
			InputBackend        string              `json:"inputBackend"`
			Ghostty             string              `json:"ghostty"`
			Accessibility       string              `json:"accessibility"`
			Agent               string              `json:"agent"`
			Socket              string              `json:"socket"`
			Config              string              `json:"config"`
			Profile             string              `json:"profile"`
			ActiveProfile       string              `json:"activeProfile"`
			Profiles            string              `json:"profiles"`
			Layout              string              `json:"layout"`
			Theme               string              `json:"theme"`
			ProfileDetail       doctorProfileDetail `json:"profileDetail"`
			Hints               []string            `json:"hints,omitempty"`
			OpenedAccessibility bool                `json:"openedAccessibility,omitempty"`
		}{
			MacOS: checks["macOS"], Platform: checks["platform"], InputBackend: checks["inputBackend"],
			Ghostty: checks["ghostty"], Accessibility: checks["accessibility"], Agent: checks["agent"],
			Socket: checks["socket"], Config: checks["config"], Profile: checks["profile"],
			ActiveProfile: checks["activeProfile"], Profiles: checks["profiles"], Layout: checks["layout"],
			Theme: checks["theme"], ProfileDetail: profileDetails, Hints: hints, OpenedAccessibility: openedAccessibility,
		}
		data, err := json.Marshal(result)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, string(data))
		return nil
	}
	fmt.Fprintln(out, "KeyGhost doctor")
	if openedAccessibility {
		fmt.Fprintln(out, "- openedAccessibility: true")
	}
	for _, key := range []string{"macOS", "platform", "inputBackend", "ghostty", "accessibility", "agent", "socket", "config", "profile", "activeProfile", "profiles", "layout", "theme"} {
		fmt.Fprintf(out, "- %s: %s\n", key, checks[key])
	}
	if profileDetails.Path != "" {
		fmt.Fprintf(out, "- profilePath: %s\n", profileDetails.Path)
	}
	for _, warning := range profileDetails.Warnings {
		fmt.Fprintf(out, "- profileWarning: %s\n", warning)
	}
	for _, errText := range profileDetails.Errors {
		fmt.Fprintf(out, "- profileError: %s\n", errText)
	}
	for _, entry := range profileDetails.Entries {
		for _, warning := range entry.Warnings {
			fmt.Fprintf(out, "- profileEntryWarning: %s: %s\n", entry.Folder, warning)
		}
		for _, errText := range entry.Errors {
			fmt.Fprintf(out, "- profileEntryError: %s: %s\n", entry.Folder, errText)
		}
	}
	for _, hint := range hints {
		fmt.Fprintf(out, "- hint: %s\n", hint)
	}
	return nil
}

var openURL = func(raw string) error {
	return exec.Command("open", raw).Run()
}

func openAccessibilitySettings() error {
	if profile.HostPlatform() != "macos" {
		return fmt.Errorf("opening Accessibility settings is only supported on macOS")
	}
	urls := []string{
		"x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility",
		"x-apple.systempreferences:com.apple.preference.security?Privacy",
	}
	var lastErr error
	for _, raw := range urls {
		if err := openURL(raw); err == nil {
			return nil
		} else {
			lastErr = err
		}
	}
	return fmt.Errorf("open Accessibility settings: %w", lastErr)
}

func runDoctorManualChecklist(out io.Writer, jsonOut bool) error {
	checks := doctorManualChecks()
	if jsonOut {
		data, err := json.Marshal(struct {
			ManualChecks []string `json:"manualChecks"`
		}{ManualChecks: checks})
		if err != nil {
			return err
		}
		fmt.Fprintln(out, string(data))
		return nil
	}
	fmt.Fprintln(out, "KeyGhost v0.1 manual acceptance checklist")
	for i, check := range checks {
		fmt.Fprintf(out, "%d. %s\n", i+1, check)
	}
	return nil
}

func doctorManualChecks() []string {
	return []string{
		"Run `keyghost doctor` and confirm accessibility is trusted after granting permission.",
		"Run `keyghost` in Ghostty and confirm the TUI reaches connected after Agent startup.",
		"Type in Ghostty, Chrome, VSCode, shell, and Codex CLI; confirm keyDown/keyUp are visible.",
		"Press left and right Shift/Control/Option/Command; confirm physical keycaps highlight by keyCode.",
		"Hold multiple keys and a repeating key; confirm history does not duplicate repeat keyDown events.",
		"Stop or disconnect the Agent; confirm status becomes disconnected and pressed keys clear.",
		"Wait for heartbeat timeout; confirm disconnected with reason heartbeatTimeout and pressed keys clear.",
		"Close KeyGhost; confirm no keyghost-agent process launched by KeyGhost remains.",
		"Use debug timestampMs or manual pressure testing; confirm local p95 input-to-TUI update target is under 50ms.",
		"Check idle CPU is under 3% and TUI + Agent resident memory is under 100MB.",
	}
}

var doctorAccessibilityStatus = accessibilityStatus

func runDoctorAcceptanceReport(out io.Writer, jsonOut bool) error {
	accessibility := doctorAccessibilityStatus()
	manualStatus := "ready-for-manual-check"
	nextActions := []string{
		"Run `make v01-check` for repeatable automated checks.",
		"Run `make v01-real-agent-smoke` to verify the real Agent connects and cleans up.",
		"Run `keyghost` and complete the manual input checks.",
		"Run the manual checks on macOS with real input before calling v0.1 complete.",
	}
	if accessibility == "untrusted" || accessibility == "manual-check-required" {
		manualStatus = "blocked-by-accessibility"
		nextActions = append([]string{
			"Run `keyghost doctor --open-accessibility` to open macOS Accessibility settings.",
			"Grant Accessibility permission, then run `keyghost doctor` again.",
		}, nextActions...)
	}
	report := struct {
		Title               string   `json:"title"`
		AutomatedCommand    string   `json:"automatedCommand"`
		AutomatedStatus     string   `json:"automatedStatus"`
		Accessibility       string   `json:"accessibility"`
		ManualStatus        string   `json:"manualStatus"`
		PendingManualChecks []string `json:"pendingManualChecks"`
		NextActions         []string `json:"nextActions"`
	}{
		Title:               "KeyGhost v0.1 acceptance report",
		AutomatedCommand:    "make v01-check",
		AutomatedStatus:     "run-required",
		Accessibility:       accessibility,
		ManualStatus:        manualStatus,
		PendingManualChecks: doctorManualChecks(),
		NextActions:         nextActions,
	}
	if jsonOut {
		data, err := json.Marshal(report)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, string(data))
		return nil
	}
	fmt.Fprintln(out, report.Title)
	fmt.Fprintf(out, "- automatedCommand: %s\n", report.AutomatedCommand)
	fmt.Fprintf(out, "- automatedStatus: %s\n", report.AutomatedStatus)
	fmt.Fprintf(out, "- accessibility: %s\n", report.Accessibility)
	fmt.Fprintf(out, "- manualStatus: %s\n", report.ManualStatus)
	fmt.Fprintln(out, "- pendingManualChecks:")
	for i, check := range report.PendingManualChecks {
		fmt.Fprintf(out, "%d. %s\n", i+1, check)
	}
	fmt.Fprintln(out, "- nextActions:")
	for _, action := range report.NextActions {
		fmt.Fprintf(out, "  - %s\n", action)
	}
	return nil
}

func doctorHints(checks map[string]string) []string {
	var hints []string
	switch checks["accessibility"] {
	case "untrusted":
		hints = append(hints, "grant Accessibility permission to the terminal app or built keyghost-agent, then run keyghost doctor again")
	case "manual-check-required":
		hints = append(hints, "run make build so doctor can ask the Swift Agent to check Accessibility trust")
	case "timeout":
		hints = append(hints, "Accessibility check timed out; rebuild the agent or run keyghost-agent --check-accessibility manually")
	}
	if checks["profile"] == profile.ErrSelectRequired.Error() || checks["activeProfile"] == "missing" || checks["activeProfile"] == "empty" || strings.HasPrefix(checks["activeProfile"], "missing-target:") {
		hints = append(hints, "run keyghost profile init-defaults if profiles are empty, then run keyghost select")
	}
	if strings.HasPrefix(checks["profile"], "ok-with-warnings:") {
		hints = append(hints, "run keyghost profile validate to inspect profile warnings")
	}
	switch checks["profiles"] {
	case "empty":
		hints = append(hints, "run keyghost profile init-defaults to create editable default profiles")
	default:
		if strings.Contains(checks["profiles"], "invalid:") {
			hints = append(hints, "run keyghost profile list and keyghost profile validate --name <folder> to inspect invalid profiles")
		}
	}
	switch checks["socket"] {
	case "missing":
		hints = append(hints, "configure a Unix socket path with --socket, KEYGHOST_SOCKET, or config.json")
	case "stale":
		hints = append(hints, "the configured socket path is stale; normal startup will remove stale socket files before listening")
	case "active":
		hints = append(hints, "the configured socket path already has an active listener; stop the other keyghost process or choose another socket")
	}
	if checks["layout"] != "ok" {
		hints = append(hints, "fix the configured legacy layout or use profile mode")
	}
	if checks["theme"] != "ok" {
		hints = append(hints, "fix the configured legacy theme or use profile mode")
	}
	return dedupeStrings(hints)
}

func dedupeStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, item := range in {
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}

type doctorProfileDetail struct {
	Active   string             `json:"active,omitempty"`
	Path     string             `json:"path,omitempty"`
	Name     string             `json:"name,omitempty"`
	Errors   []string           `json:"errors,omitempty"`
	Warnings []string           `json:"warnings,omitempty"`
	Entries  []doctorProfileRow `json:"entries,omitempty"`
}

type doctorProfileRow struct {
	Folder   string   `json:"folder"`
	Name     string   `json:"name,omitempty"`
	Valid    bool     `json:"valid"`
	Error    string   `json:"error,omitempty"`
	Errors   []string `json:"errors,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

func doctorProfileDetails(pathOverride string) doctorProfileDetail {
	detail := doctorProfileDetail{}
	if active, err := profile.ReadActiveProfile(); err == nil {
		detail.Active = active
	}
	_, loadedPath, err := profile.LoadRuntime(pathOverride)
	if err != nil {
		detail.Errors = append(detail.Errors, err.Error())
	} else {
		report := profile.ValidateFile(loadedPath)
		detail.Path = loadedPath
		detail.Name = report.Profile
		detail.Errors = append(detail.Errors, report.Errors...)
		detail.Warnings = append(detail.Warnings, report.Warnings...)
	}
	entries, err := profile.ListProfiles()
	if err != nil {
		detail.Errors = append(detail.Errors, err.Error())
		return detail
	}
	for _, entry := range entries {
		row := doctorProfileRow{
			Folder: entry.Folder,
			Name:   entry.Name,
			Valid:  entry.Valid,
			Error:  entry.Error,
		}
		report := profile.ValidateFile(entry.Path)
		if report.Profile != "" {
			row.Name = report.Profile
		}
		row.Errors = append(row.Errors, report.Errors...)
		row.Warnings = append(row.Warnings, report.Warnings...)
		if len(row.Errors) > 0 {
			row.Valid = false
		}
		detail.Entries = append(detail.Entries, row)
	}
	return detail
}

func ghosttyStatus() string {
	if os.Getenv("TERM_PROGRAM") == "ghostty" || os.Getenv("GHOSTTY_RESOURCES_DIR") != "" {
		return "detected"
	}
	return "not-detected"
}

func fileStatus(path string) string {
	if _, err := os.Stat(path); err == nil {
		return "ok"
	}
	return "missing"
}

func accessibilityStatus() string {
	return accessibilityStatusWithAgentPath(filepath.Join("agent-macos", ".build", "debug", "keyghost-agent"))
}

func accessibilityStatusWithAgentPath(agentPath string) string {
	if profile.HostPlatform() != "macos" {
		return "not-applicable"
	}
	if _, err := os.Stat(agentPath); err != nil {
		if os.IsNotExist(err) {
			return "manual-check-required"
		}
		return err.Error()
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, agentPath, "--check-accessibility").CombinedOutput()
	status := strings.TrimSpace(string(out))
	if ctx.Err() == context.DeadlineExceeded {
		return "timeout"
	}
	if status == "trusted" || status == "untrusted" {
		return status
	}
	if err != nil {
		return err.Error()
	}
	if status == "" {
		return "unknown"
	}
	return status
}

func configStatus(cfg config.Config) string {
	if cfg == (config.Config{}) {
		return "default"
	}
	return "ok"
}

func checkSocketPath(path string) string {
	if path == "" {
		return "missing"
	}
	if _, err := os.Stat(path); err == nil {
		conn, dialErr := net.DialTimeout("unix", path, 100*time.Millisecond)
		if dialErr == nil {
			_ = conn.Close()
			return "active"
		}
		return "stale"
	}
	return "ok"
}

func checkLayout(name string) string {
	if _, err := loadLayout(name); err != nil {
		return err.Error()
	}
	return "ok"
}

func checkTheme(name string) string {
	if _, err := loadTheme(name); err != nil {
		return err.Error()
	}
	return "ok"
}

func checkProfile(path string) string {
	loaded, loadedPath, err := profile.LoadRuntime(path)
	if err != nil {
		return err.Error()
	}
	if err := loaded.Validate(); err != nil {
		return err.Error()
	}
	report := profile.ValidateFile(loadedPath)
	if !report.OK() {
		return strings.Join(report.Errors, "; ")
	}
	if len(report.Warnings) > 0 {
		return fmt.Sprintf("ok-with-warnings:%d", len(report.Warnings))
	}
	return "ok"
}

func checkActiveProfile() string {
	active, err := profile.ReadActiveProfile()
	if err != nil {
		if os.IsNotExist(err) {
			return "missing"
		}
		return err.Error()
	}
	if strings.TrimSpace(active) == "" {
		return "empty"
	}
	path, err := profile.ProfilePath(active)
	if err != nil {
		return err.Error()
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return "missing-target:" + active
		}
		return err.Error()
	}
	return active
}

func checkProfilesDir() string {
	entries, err := profile.ListProfiles()
	if err != nil {
		return err.Error()
	}
	if len(entries) == 0 {
		return "empty"
	}
	valid := 0
	invalid := 0
	for _, entry := range entries {
		if entry.Valid {
			valid++
		} else {
			invalid++
		}
	}
	if invalid > 0 {
		return fmt.Sprintf("valid:%d invalid:%d", valid, invalid)
	}
	return fmt.Sprintf("valid:%d", valid)
}

func acceptWithTimeout(ln net.Listener, timeout time.Duration, agent *runningAgent) (net.Conn, error) {
	type result struct {
		conn net.Conn
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		conn, err := ln.Accept()
		ch <- result{conn: conn, err: err}
	}()
	var agentDone <-chan struct{}
	if agent != nil {
		agentDone = agent.done
	}
	select {
	case res := <-ch:
		return res.conn, res.err
	case <-agentDone:
		_ = ln.Close()
		err := agent.waitErr()
		if err != nil {
			return nil, fmt.Errorf("agent exited before connecting: %w", err)
		}
		return nil, fmt.Errorf("agent exited before connecting")
	case <-time.After(timeout):
		_ = ln.Close()
		return nil, fmt.Errorf("timed out waiting for agent socket connection")
	}
}
