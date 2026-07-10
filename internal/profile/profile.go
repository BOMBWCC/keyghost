package profile

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"keyghost/internal/layout"
)

const (
	DefaultPresetName = "80"
)

var ErrSelectRequired = errors.New("profile selection required")

type Profile struct {
	Version     int          `json:"version"`
	ProfileID   string       `json:"profileId"`
	Name        string       `json:"name"`
	Description string       `json:"description,omitempty"`
	Generator   string       `json:"generator,omitempty"`
	GeneratedAt string       `json:"generatedAt,omitempty"`
	Source      Source       `json:"source"`
	Files       Files        `json:"files,omitempty"`
	MergePolicy MergePolicy  `json:"mergePolicy,omitempty"`
	Theme       ThemeChoice  `json:"theme,omitempty"`
	Matrix      Matrix       `json:"matrix,omitempty"`
	Layout      LayoutSpec   `json:"layout,omitempty"`
	Bindings    BindingsFile `json:"bindings,omitempty"`
	Colors      ColorsFile   `json:"colors,omitempty"`
	Effects     EffectsFile  `json:"effects,omitempty"`
}

type Source struct {
	Type      string `json:"type"`
	Path      string `json:"path"`
	VendorID  string `json:"vendorId"`
	ProductID string `json:"productId"`
	Hash      string `json:"hash,omitempty"`
}

type Files struct {
	Layout   string `json:"layout,omitempty"`
	Bindings string `json:"bindings,omitempty"`
	Colors   string `json:"colors,omitempty"`
	Effects  string `json:"effects,omitempty"`
}

type MergePolicy struct {
	InlineOverridesFiles bool `json:"inlineOverridesFiles,omitempty"`
}

type ThemeChoice struct {
	Static  string `json:"static,omitempty"`
	Dynamic string `json:"dynamic,omitempty"`
}

type Matrix struct {
	Rows int `json:"rows,omitempty"`
	Cols int `json:"cols,omitempty"`
}

type Bounds struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

type LayoutSpec struct {
	Unit             float64   `json:"unit"`
	CoordinateSystem string    `json:"coordinateSystem,omitempty"`
	Bounds           *Bounds   `json:"bounds,omitempty"`
	Keys             []Key     `json:"keys"`
	Controls         []Control `json:"controls,omitempty"`
}

type Key struct {
	ID      string    `json:"id"`
	Matrix  string    `json:"matrix,omitempty"`
	X       float64   `json:"x"`
	Y       float64   `json:"y"`
	W       float64   `json:"w"`
	H       float64   `json:"h"`
	Source  KeySource `json:"source,omitempty"`
	Enabled bool      `json:"enabled"`
	Visible bool      `json:"visible"`
}

type Control struct {
	ID      string  `json:"id"`
	Type    string  `json:"type"`
	Label   string  `json:"label,omitempty"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	W       float64 `json:"w"`
	H       float64 `json:"h"`
	Enabled bool    `json:"enabled"`
	Visible bool    `json:"visible"`
}

type KeySource struct {
	Type      string `json:"type,omitempty"`
	RowIndex  int    `json:"rowIndex"`
	ItemIndex int    `json:"itemIndex"`
}

type BindingsFile struct {
	Version int                `json:"version,omitempty"`
	Entries map[string]Binding `json:"bindings,omitempty"`
}

type Binding struct {
	DefaultID   string `json:"defaultId,omitempty"`
	Label       string `json:"label"`
	Interactive bool   `json:"interactive"`
	Input       Input  `json:"input"`
}

type Input struct {
	Type     string `json:"type"`
	Platform string `json:"platform,omitempty"`
	Backend  string `json:"backend,omitempty"`
	KeyCode  *int   `json:"keyCode"`
	Code     string `json:"code,omitempty"`
}

type ColorsFile struct {
	Version   int               `json:"version,omitempty"`
	Name      string            `json:"name,omitempty"`
	Type      string            `json:"type,omitempty"`
	KeyGroups map[string]string `json:"keyGroups,omitempty"`
	Colors    Colors            `json:"colors"`
}

type Colors struct {
	Defaults ColorSpec            `json:"defaults"`
	Groups   map[string]ColorSpec `json:"groups"`
	Keys     map[string]ColorSpec `json:"keys"`
}

type ColorSpec struct {
	Fg            string `json:"fg,omitempty"`
	Bg            string `json:"bg,omitempty"`
	Border        string `json:"border,omitempty"`
	PressedFg     string `json:"pressedFg,omitempty"`
	PressedBg     string `json:"pressedBg,omitempty"`
	PressedBorder string `json:"pressedBorder,omitempty"`
}

type EffectsFile struct {
	Version int     `json:"version,omitempty"`
	Name    string  `json:"name,omitempty"`
	Type    string  `json:"type,omitempty"`
	Effects Effects `json:"effects"`
}

type Effects struct {
	Enabled  bool                       `json:"enabled"`
	Active   string                     `json:"active"`
	Priority string                     `json:"priority,omitempty"`
	Presets  map[string]json.RawMessage `json:"presets"`
}

type DiskSet struct {
	Profile Profile
	Layout  LayoutFile
	Binding BindingsFile
	Colors  ColorsFile
	Effects EffectsFile
}

type LayoutFile struct {
	Version int        `json:"version"`
	Matrix  Matrix     `json:"matrix"`
	Layout  LayoutSpec `json:"layout"`
}

type ProfileEntry struct {
	Folder string
	Name   string
	Path   string
	Valid  bool
	Error  string
}

type ThemeEntry struct {
	Name    string
	Path    string
	BuiltIn bool
}

type ValidationReport struct {
	Path     string   `json:"path"`
	Profile  string   `json:"profile"`
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
}

func (r ValidationReport) OK() bool {
	return len(r.Errors) == 0
}

func ConfigRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "keyghost"), nil
}

func ProfilesDir() (string, error) {
	root, err := ConfigRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "profiles"), nil
}

func ThemesDir() (string, error) {
	root, err := ConfigRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "themes"), nil
}

func StaticThemesDir() (string, error) {
	root, err := ThemesDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "static"), nil
}

func DynamicThemesDir() (string, error) {
	root, err := ThemesDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "dynamic"), nil
}

func ActiveProfilePath() (string, error) {
	root, err := ConfigRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "active-profile"), nil
}

func LoadRuntime(path string) (Profile, string, error) {
	if path != "" {
		loaded, err := LoadFile(path)
		return loaded, path, err
	}
	active, err := ReadActiveProfile()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Profile{}, "", ErrSelectRequired
		}
		return Profile{}, "", err
	}
	if active == "" {
		return Profile{}, "", ErrSelectRequired
	}
	path, err = ProfilePath(active)
	if err != nil {
		return Profile{}, "", err
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return Profile{}, path, ErrSelectRequired
		}
		return Profile{}, path, err
	}
	loaded, err := LoadFile(path)
	return loaded, path, err
}

func ReadActiveProfile() (string, error) {
	path, err := ActiveProfilePath()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

func SetActiveProfile(folder string) error {
	if strings.TrimSpace(folder) == "" {
		return fmt.Errorf("profile folder is required")
	}
	root, err := ConfigRoot()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	path, err := ActiveProfilePath()
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(folder+"\n"), 0o644)
}

func ProfilePath(folder string) (string, error) {
	dir, err := ProfileDir(folder)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "profile.json"), nil
}

func ProfileDir(folder string) (string, error) {
	if strings.TrimSpace(folder) == "" {
		return "", fmt.Errorf("profile folder is required")
	}
	if filepath.Base(folder) != folder {
		return "", fmt.Errorf("profile folder must not contain path separators")
	}
	root, err := ProfilesDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, folder), nil
}

func ListProfiles() ([]ProfileEntry, error) {
	root, err := ProfilesDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return []ProfileEntry{}, nil
		}
		return nil, err
	}
	out := []ProfileEntry{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		folder := entry.Name()
		path := filepath.Join(root, folder, "profile.json")
		item := ProfileEntry{Folder: folder, Path: path}
		p, err := LoadFile(path)
		if err != nil {
			item.Valid = false
			item.Error = err.Error()
		} else {
			item.Valid = true
			item.Name = p.Name
		}
		out = append(out, item)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Folder < out[j].Folder })
	return out, nil
}

func InitDefaultProfiles(force bool) ([]string, error) {
	mapping := []struct {
		preset string
		folder string
	}{
		{"60", "NuPhy-Air60-V2"},
		{"80", "NuPhy-Air75-V2"},
		{"100", "NuPhy-Air96-V2"},
	}
	written := []string{}
	for _, item := range mapping {
		set, err := GeneratePreset(item.preset)
		if err != nil {
			return written, err
		}
		dir, err := ProfileDir(item.folder)
		if err != nil {
			return written, err
		}
		if _, err := os.Stat(dir); err == nil && !force {
			continue
		} else if err != nil && !os.IsNotExist(err) {
			return written, err
		}
		if force {
			if err := os.RemoveAll(dir); err != nil {
				return written, err
			}
		}
		if err := SaveSplitNoBackup(filepath.Join(dir, "profile.json"), set); err != nil {
			return written, err
		}
		written = append(written, item.folder)
	}
	return written, nil
}

func InitDefaultThemes(force bool) ([]string, error) {
	written := []string{}
	staticDir, err := StaticThemesDir()
	if err != nil {
		return written, err
	}
	dynamicDir, err := DynamicThemesDir()
	if err != nil {
		return written, err
	}
	for _, dir := range []string{staticDir, dynamicDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return written, err
		}
	}
	for _, name := range StaticThemeNames() {
		colors, ok := StaticTheme(name)
		if !ok {
			continue
		}
		path := filepath.Join(staticDir, name+".json")
		if _, err := os.Stat(path); err == nil && !force {
			continue
		} else if err != nil && !os.IsNotExist(err) {
			return written, err
		}
		if err := writeThemeJSON(path, ColorsFile{Version: 1, Name: name, Type: "static", Colors: colors}); err != nil {
			return written, err
		}
		written = append(written, filepath.Join("static", name+".json"))
	}
	for _, name := range DynamicThemeNames() {
		effects, ok := DynamicTheme(name)
		if !ok {
			continue
		}
		path := filepath.Join(dynamicDir, name+".json")
		if _, err := os.Stat(path); err == nil && !force {
			continue
		} else if err != nil && !os.IsNotExist(err) {
			return written, err
		}
		if err := writeThemeJSON(path, EffectsFile{Version: 1, Name: name, Type: "dynamic", Effects: effects}); err != nil {
			return written, err
		}
		written = append(written, filepath.Join("dynamic", name+".json"))
	}
	return written, nil
}

func writeThemeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func SaveSplitNoBackup(profilePath string, set DiskSet) error {
	return saveSplit(profilePath, set, false)
}

func CreateImportedProfile(viaPath string) (string, string, error) {
	set, err := GenerateFromFile(viaPath)
	if err != nil {
		return "", "", err
	}
	base := slug(strings.TrimSuffix(filepath.Base(viaPath), filepath.Ext(viaPath)))
	if base == "" {
		base = "profile"
	}
	folder, err := nextAvailableProfileFolder(base)
	if err != nil {
		return "", "", err
	}
	path, err := ProfilePath(folder)
	if err != nil {
		return "", "", err
	}
	if err := SaveSplitNoBackup(path, set); err != nil {
		return "", "", err
	}
	return folder, path, nil
}

func nextAvailableProfileFolder(base string) (string, error) {
	for i := 0; ; i++ {
		folder := base
		if i > 0 {
			folder = fmt.Sprintf("%s-%d", base, i)
		}
		dir, err := ProfileDir(folder)
		if err != nil {
			return "", err
		}
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			return folder, nil
		} else if err != nil {
			return "", err
		}
	}
}

func LoadFile(path string) (Profile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Profile{}, err
	}
	var p Profile
	if err := json.Unmarshal(data, &p); err != nil {
		return Profile{}, err
	}
	base := filepath.Dir(path)
	if p.Files.Layout != "" {
		var lf LayoutFile
		if err := readJSON(filepath.Join(base, p.Files.Layout), &lf); err != nil {
			return Profile{}, fmt.Errorf("load layout file: %w", err)
		}
		p.Matrix = lf.Matrix
		p.Layout = lf.Layout
	}
	if p.Files.Bindings != "" {
		if err := readJSON(filepath.Join(base, p.Files.Bindings), &p.Bindings); err != nil {
			return Profile{}, fmt.Errorf("load bindings file: %w", err)
		}
	}
	if p.Files.Colors != "" {
		if err := readJSON(filepath.Join(base, p.Files.Colors), &p.Colors); err != nil {
			return Profile{}, fmt.Errorf("load colors file: %w", err)
		}
	}
	if p.Files.Effects != "" {
		if err := readJSON(filepath.Join(base, p.Files.Effects), &p.Effects); err != nil {
			return Profile{}, fmt.Errorf("load effects file: %w", err)
		}
	}
	p.applyDefaults()
	if err := p.applySelectedThemes(); err != nil {
		return Profile{}, err
	}
	if err := p.Validate(); err != nil {
		return Profile{}, err
	}
	return p, nil
}

func ValidateFile(path string) ValidationReport {
	report := ValidationReport{Path: path}
	p, err := LoadFile(path)
	if err != nil {
		report.Errors = append(report.Errors, err.Error())
		return report
	}
	report.Profile = p.Name
	report.Warnings = append(report.Warnings, p.validationWarnings()...)
	return report
}

func (p *Profile) applySelectedThemes() error {
	staticName := normalizeThemeName(p.Theme.Static)
	if staticName != "" && staticName != "default" {
		colors, err := LoadStaticTheme(staticName)
		if err != nil {
			return fmt.Errorf("load static theme %q: %w", staticName, err)
		}
		p.Colors.Colors = colors
	}
	dynamicName := normalizeThemeName(p.Theme.Dynamic)
	if dynamicName != "" && dynamicName != "default" {
		effects, err := LoadDynamicTheme(dynamicName)
		if err != nil {
			return fmt.Errorf("load dynamic theme %q: %w", dynamicName, err)
		}
		p.Effects.Effects = effects
	}
	return nil
}

func (p Profile) validationWarnings() []string {
	warnings := []string{}
	keyByCode := map[string]string{}
	visibleKeys := []Key{}
	for _, key := range p.Layout.Keys {
		if key.Enabled && key.Visible {
			visibleKeys = append(visibleKeys, key)
		}
		b := p.BindingFor(key.ID)
		if !key.Visible && b.Interactive {
			warnings = append(warnings, fmt.Sprintf("key %q is invisible but interactive", key.ID))
		}
		if !key.Enabled && b.Interactive {
			warnings = append(warnings, fmt.Sprintf("key %q is disabled but interactive", key.ID))
		}
		if b.Interactive && (b.Input.Type == "none" || b.Input.KeyCode == nil) {
			warnings = append(warnings, fmt.Sprintf("key %q is interactive but has no keyCode", key.ID))
		}
		if b.Input.KeyCode != nil {
			scope := b.Input.Platform + "/" + b.Input.Backend + "/" + strconv.Itoa(*b.Input.KeyCode)
			if existing := keyByCode[scope]; existing != "" && existing != key.ID {
				warnings = append(warnings, fmt.Sprintf("duplicate keyCode %d for %q and %q", *b.Input.KeyCode, existing, key.ID))
			} else {
				keyByCode[scope] = key.ID
			}
		}
	}
	for i := 0; i < len(visibleKeys); i++ {
		for j := i + 1; j < len(visibleKeys); j++ {
			a := visibleKeys[i]
			b := visibleKeys[j]
			if a.Y != b.Y {
				continue
			}
			if a.X < b.X+b.W && b.X < a.X+a.W {
				warnings = append(warnings, fmt.Sprintf("visible keys %q and %q overlap on row y=%g", a.ID, b.ID, a.Y))
			}
		}
	}
	if p.Effects.Effects.Enabled && !SupportedEffectName(p.Effects.Effects.Active) {
		warnings = append(warnings, fmt.Sprintf("effect %q is configured but not supported", p.Effects.Effects.Active))
	}
	return warnings
}

func readJSON(path string, out any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

func SaveSplitWithBackup(profilePath string, set DiskSet) error {
	return saveSplit(profilePath, set, true)
}

func saveSplit(profilePath string, set DiskSet, backup bool) error {
	dir := filepath.Dir(profilePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	files := map[string]any{
		profilePath:                         set.Profile,
		filepath.Join(dir, "layout.json"):   set.Layout,
		filepath.Join(dir, "bindings.json"): set.Binding,
		filepath.Join(dir, "colors.json"):   set.Colors,
		filepath.Join(dir, "effects.json"):  set.Effects,
	}
	if backup {
		for path := range files {
			if existing, err := os.ReadFile(path); err == nil {
				if err := os.WriteFile(path+".bak", existing, 0o644); err != nil {
					return err
				}
			} else if !os.IsNotExist(err) {
				return err
			}
		}
	}
	for path, value := range files {
		data, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return err
		}
		data = append(data, '\n')
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func profileShell(p Profile) Profile {
	p.Matrix = Matrix{}
	p.Layout = LayoutSpec{}
	p.Bindings = BindingsFile{}
	p.Colors = ColorsFile{}
	p.Effects = EffectsFile{}
	p.Files = Files{Layout: "./layout.json", Bindings: "./bindings.json", Colors: "./colors.json", Effects: "./effects.json"}
	p.MergePolicy = MergePolicy{InlineOverridesFiles: true}
	return p
}

func (p *Profile) applyDefaults() {
	if p.Version == 0 {
		p.Version = 1
	}
	if p.Generator == "" {
		p.Generator = "keyghost"
	}
	if p.Layout.Unit == 0 {
		p.Layout.Unit = 4
	}
	if p.Layout.CoordinateSystem == "" {
		p.Layout.CoordinateSystem = "kle-unit"
	}
	if p.Bindings.Entries == nil {
		p.Bindings.Entries = map[string]Binding{}
	}
	for i := range p.Layout.Keys {
		id := p.Layout.Keys[i].ID
		b := p.Bindings.Entries[id]
		if b.Input.Type == "" {
			b.Input.Type = "none"
		}
		if b.Input.Platform == "" {
			b.Input.Platform = HostPlatform()
		}
		if b.Input.Backend == "" {
			b.Input.Backend = HostInputBackend()
		}
		if b.Input.Type == "none" {
			b.Interactive = false
		}
		p.Bindings.Entries[id] = b
	}
	if p.Colors.KeyGroups == nil {
		p.Colors.KeyGroups = map[string]string{}
	}
	if p.Colors.Colors.Groups == nil {
		p.Colors.Colors.Groups = map[string]ColorSpec{}
	}
	if p.Colors.Colors.Keys == nil {
		p.Colors.Colors.Keys = map[string]ColorSpec{}
	}
	if p.Effects.Effects.Active == "" {
		p.Effects.Effects.Active = "static"
	}
	if p.Effects.Effects.Priority == "" {
		p.Effects.Effects.Priority = "pressed-over-effect"
	}
	if p.Effects.Effects.Presets == nil {
		p.Effects.Effects.Presets = map[string]json.RawMessage{"static": json.RawMessage(`{"type":"static"}`)}
	}
}

func (p Profile) Validate() error {
	if p.Version != 1 {
		return fmt.Errorf("profile version must be 1")
	}
	if p.ProfileID == "" {
		return fmt.Errorf("profileId is required")
	}
	if p.Name == "" {
		return fmt.Errorf("profile name is required")
	}
	if p.Layout.Unit <= 0 {
		return fmt.Errorf("profile layout unit must be positive")
	}
	if len(p.Layout.Keys) == 0 {
		return fmt.Errorf("profile layout keys are required")
	}
	seenIDs := map[string]bool{}
	seenMatrix := map[string]string{}
	for _, key := range p.Layout.Keys {
		if key.ID == "" {
			return fmt.Errorf("profile key id is required")
		}
		if seenIDs[key.ID] {
			return fmt.Errorf("duplicate profile key id %q", key.ID)
		}
		seenIDs[key.ID] = true
		if key.W <= 0 || key.H <= 0 {
			return fmt.Errorf("profile key %q width and height must be positive", key.ID)
		}
		if key.Matrix != "" {
			if existing, ok := seenMatrix[key.Matrix]; ok {
				return fmt.Errorf("duplicate matrix %q for %q and %q", key.Matrix, existing, key.ID)
			}
			seenMatrix[key.Matrix] = key.ID
			if err := p.validateMatrixCoord(key.Matrix); err != nil {
				return fmt.Errorf("key %q: %w", key.ID, err)
			}
		}
	}
	for _, control := range p.Layout.Controls {
		if control.ID == "" {
			return fmt.Errorf("profile control id is required")
		}
		if seenIDs[control.ID] {
			return fmt.Errorf("duplicate profile id %q", control.ID)
		}
		seenIDs[control.ID] = true
		if control.Type == "" {
			return fmt.Errorf("profile control %q type is required", control.ID)
		}
		if control.W <= 0 || control.H <= 0 {
			return fmt.Errorf("profile control %q width and height must be positive", control.ID)
		}
	}
	for id := range p.Bindings.Entries {
		if !seenIDs[id] {
			return fmt.Errorf("binding references unknown key %q", id)
		}
	}
	for id := range p.Colors.KeyGroups {
		if !seenIDs[id] {
			return fmt.Errorf("color group references unknown key %q", id)
		}
	}
	for id := range p.Colors.Colors.Keys {
		if !seenIDs[id] {
			return fmt.Errorf("color override references unknown key %q", id)
		}
	}
	return nil
}

func (p Profile) validateMatrixCoord(coord string) error {
	if p.Matrix.Rows == 0 || p.Matrix.Cols == 0 {
		return nil
	}
	parts := strings.Split(coord, ",")
	if len(parts) != 2 {
		return fmt.Errorf("invalid matrix coordinate %q", coord)
	}
	row, rowErr := strconv.Atoi(parts[0])
	col, colErr := strconv.Atoi(parts[1])
	if rowErr != nil || colErr != nil {
		return fmt.Errorf("invalid matrix coordinate %q", coord)
	}
	if row < 0 || row >= p.Matrix.Rows || col < 0 || col >= p.Matrix.Cols {
		return fmt.Errorf("matrix coordinate %q outside %dx%d", coord, p.Matrix.Rows, p.Matrix.Cols)
	}
	return nil
}

func (p Profile) ToLayout() layout.Layout {
	keys := make([]layout.Keycap, 0, len(p.Layout.Keys))
	for _, key := range p.Layout.Keys {
		if !key.Enabled || !key.Visible {
			continue
		}
		binding := p.BindingFor(key.ID)
		keyCode := 0
		if binding.Interactive && binding.Input.KeyCode != nil {
			keyCode = *binding.Input.KeyCode
		}
		keys = append(keys, layout.Keycap{
			ID: key.ID, Label: binding.Label, KeyCode: keyCode,
			Matrix: key.Matrix, Group: p.ColorGroupFor(key.ID),
			X: key.X, Y: key.Y, W: key.W, H: key.H,
		})
	}
	return layout.Layout{Name: p.Name, Unit: p.Layout.Unit, Keys: keys}
}

func (p Profile) BindingFor(id string) Binding {
	if b, ok := p.Bindings.Entries[id]; ok {
		return b
	}
	return Binding{Input: Input{Type: "none", Platform: HostPlatform(), Backend: HostInputBackend()}}
}

func (p Profile) ColorGroupFor(id string) string {
	if group := p.Colors.KeyGroups[id]; group != "" {
		return group
	}
	return "any"
}

func (p Profile) IsInteractive(key Key) bool {
	b := p.BindingFor(key.ID)
	return key.Enabled && key.Visible && b.Interactive && b.Input.Type != "none" && b.Input.KeyCode != nil
}

func (p Profile) KeyCodeFor(key Key) (int, bool) {
	if !p.IsInteractive(key) {
		return 0, false
	}
	return *p.BindingFor(key.ID).Input.KeyCode, true
}

func (p Profile) ResolveColors(key Key, pressed bool) ColorSpec {
	return p.ResolveColorsAt(key, pressed, 0)
}

func (p Profile) ResolveColorsAt(key Key, pressed bool, frameMs int64) ColorSpec {
	resolved := p.Colors.Colors.Defaults
	if group, ok := p.Colors.Colors.Groups[p.ColorGroupFor(key.ID)]; ok {
		resolved = mergeColor(resolved, group)
	}
	if keyColor, ok := p.Colors.Colors.Keys[key.ID]; ok {
		resolved = mergeColor(resolved, keyColor)
	}
	if !pressed {
		if effectColor, ok := p.activeAnimatedEffectColor(key, frameMs); ok {
			resolved = mergeColor(resolved, effectColor)
		}
	}
	if pressed {
		effectColor, hasEffectColor := p.activeReactivePressedColor()
		if hasEffectColor && p.Effects.Effects.Priority != "effect-over-pressed" {
			resolved = mergeColor(resolved, effectColor)
		}
		if resolved.PressedFg != "" {
			resolved.Fg = resolved.PressedFg
		}
		if resolved.PressedBg != "" {
			resolved.Bg = resolved.PressedBg
		}
		if resolved.PressedBorder != "" {
			resolved.Border = resolved.PressedBorder
		}
		if hasEffectColor && p.Effects.Effects.Priority == "effect-over-pressed" {
			resolved = applyPressedColorSpec(resolved, effectColor)
		}
	}
	return resolved
}

type animatedEffectPreset struct {
	Type      string   `json:"type"`
	Direction string   `json:"direction"`
	Speed     float64  `json:"speed"`
	Colors    []string `json:"colors"`
}

func (p Profile) activeAnimatedEffectColor(key Key, frameMs int64) (ColorSpec, bool) {
	effects := p.Effects.Effects
	if !effects.Enabled {
		return ColorSpec{}, false
	}
	active := strings.ToLower(strings.TrimSpace(effects.Active))
	if active != "breathing" && active != "wave" && active != "rainbow" {
		return ColorSpec{}, false
	}
	raw, ok := effects.Presets[effects.Active]
	if !ok {
		raw, ok = effects.Presets[active]
	}
	if !ok {
		return ColorSpec{}, false
	}
	var preset animatedEffectPreset
	if err := json.Unmarshal(raw, &preset); err != nil {
		return ColorSpec{}, false
	}
	if preset.Type != "" && strings.ToLower(strings.TrimSpace(preset.Type)) != active {
		return ColorSpec{}, false
	}
	speed := preset.Speed
	if speed <= 0 {
		speed = 1
	}
	var hexColor string
	switch active {
	case "breathing":
		hexColor = breathingColor(preset.Colors, frameMs, speed)
	case "wave":
		hexColor = waveColor(preset.Colors, key, frameMs, speed, preset.Direction)
	case "rainbow":
		hexColor = rainbowColor(key, frameMs, speed, preset.Direction)
	}
	if hexColor == "" {
		return ColorSpec{}, false
	}
	return ColorSpec{Bg: hexColor, Border: hexColor}, true
}

func breathingColor(colors []string, frameMs int64, speed float64) string {
	if len(colors) == 0 {
		return ""
	}
	if len(colors) == 1 {
		return colors[0]
	}
	phase := math.Sin(float64(frameMs) / 1000 * speed * math.Pi * 2)
	t := (phase + 1) / 2
	return blendHex(colors[0], colors[1], t)
}

func waveColor(colors []string, key Key, frameMs int64, speed float64, direction string) string {
	if len(colors) == 0 {
		return ""
	}
	if len(colors) == 1 {
		return colors[0]
	}
	axis := key.X
	if direction == "top-to-bottom" || direction == "bottom-to-top" {
		axis = key.Y
	}
	dir := 1.0
	if direction == "right-to-left" || direction == "bottom-to-top" {
		dir = -1
	}
	position := axis*0.2 + dir*float64(frameMs)/1000*speed
	t := position - math.Floor(position)
	scaled := t * float64(len(colors))
	idx := int(math.Floor(scaled)) % len(colors)
	next := (idx + 1) % len(colors)
	return blendHex(colors[idx], colors[next], scaled-math.Floor(scaled))
}

func rainbowColor(key Key, frameMs int64, speed float64, direction string) string {
	axis := key.X
	if direction == "top-to-bottom" || direction == "bottom-to-top" {
		axis = key.Y
	}
	dir := 1.0
	if direction == "right-to-left" || direction == "bottom-to-top" {
		dir = -1
	}
	hue := math.Mod(axis*30+dir*float64(frameMs)/1000*speed*120, 360)
	if hue < 0 {
		hue += 360
	}
	return hsvHex(hue, 0.75, 0.95)
}

func (p Profile) activeReactivePressedColor() (ColorSpec, bool) {
	effects := p.Effects.Effects
	if !effects.Enabled || strings.ToLower(strings.TrimSpace(effects.Active)) != "reactive" {
		return ColorSpec{}, false
	}
	raw, ok := effects.Presets[effects.Active]
	if !ok {
		raw, ok = effects.Presets["reactive"]
	}
	if !ok {
		return ColorSpec{}, false
	}
	var preset struct {
		Type          string `json:"type"`
		PressedFg     string `json:"pressedFg"`
		PressedBg     string `json:"pressedBg"`
		PressedBorder string `json:"pressedBorder"`
	}
	if err := json.Unmarshal(raw, &preset); err != nil {
		return ColorSpec{}, false
	}
	if preset.Type != "" && preset.Type != "reactive" {
		return ColorSpec{}, false
	}
	color := ColorSpec{
		PressedFg:     preset.PressedFg,
		PressedBg:     preset.PressedBg,
		PressedBorder: preset.PressedBorder,
	}
	return color, color.PressedFg != "" || color.PressedBg != "" || color.PressedBorder != ""
}

func applyPressedColorSpec(base, pressed ColorSpec) ColorSpec {
	if pressed.PressedFg != "" {
		base.Fg = pressed.PressedFg
	}
	if pressed.PressedBg != "" {
		base.Bg = pressed.PressedBg
	}
	if pressed.PressedBorder != "" {
		base.Border = pressed.PressedBorder
	}
	return base
}

func mergeColor(base, next ColorSpec) ColorSpec {
	if next.Fg != "" {
		base.Fg = next.Fg
	}
	if next.Bg != "" {
		base.Bg = next.Bg
	}
	if next.Border != "" {
		base.Border = next.Border
	}
	if next.PressedFg != "" {
		base.PressedFg = next.PressedFg
	}
	if next.PressedBg != "" {
		base.PressedBg = next.PressedBg
	}
	if next.PressedBorder != "" {
		base.PressedBorder = next.PressedBorder
	}
	return base
}

func blendHex(a, b string, t float64) string {
	ar, ag, ab, okA := parseHexColor(a)
	br, bg, bb, okB := parseHexColor(b)
	if !okA || !okB {
		return ""
	}
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	r := int(math.Round(float64(ar)*(1-t) + float64(br)*t))
	g := int(math.Round(float64(ag)*(1-t) + float64(bg)*t))
	bl := int(math.Round(float64(ab)*(1-t) + float64(bb)*t))
	return fmt.Sprintf("#%02x%02x%02x", r, g, bl)
}

func parseHexColor(color string) (int, int, int, bool) {
	color = strings.TrimPrefix(strings.TrimSpace(color), "#")
	if len(color) != 6 {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(color, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return int((v >> 16) & 0xff), int((v >> 8) & 0xff), int(v & 0xff), true
}

func hsvHex(h, s, v float64) string {
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := v - c
	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return fmt.Sprintf("#%02x%02x%02x",
		int(math.Round((r+m)*255)),
		int(math.Round((g+m)*255)),
		int(math.Round((b+m)*255)),
	)
}

func GenerateFromFile(path string) (DiskSet, error) {
	return GenerateFromVIA(path)
}

func GeneratePreset(name string) (DiskSet, error) {
	if set, ok, err := loadPresetDiskSet(name); ok || err != nil {
		return set, err
	}
	if set, ok, err := generatePresetFromBundledVIA(name); ok || err != nil {
		return set, err
	}
	spec, err := presetSpecFor(name)
	if err != nil {
		return DiskSet{}, err
	}
	keys := make([]Key, 0, len(spec.keys))
	bindings := make(map[string]Binding, len(spec.keys))
	keyGroups := make(map[string]string, len(spec.keys))
	maxCols := 0
	rowCols := map[int]int{}
	for _, item := range spec.keys {
		row := int(item.y)
		col := rowCols[row]
		rowCols[row]++
		id := fmt.Sprintf("m%d_%d", row, col)
		matrix := fmt.Sprintf("%d,%d", row, col)
		keys = append(keys, Key{
			ID: id, Matrix: matrix, X: item.x, Y: item.y, W: item.w, H: item.h,
			Source:  KeySource{Type: "preset", RowIndex: row, ItemIndex: col},
			Enabled: true, Visible: true,
		})
		bindings[id] = presetBinding(item)
		keyGroups[id] = item.group
		if col+1 > maxCols {
			maxCols = col + 1
		}
	}
	matrix := Matrix{Rows: spec.rows, Cols: maxCols}
	layoutSpec := LayoutSpec{Unit: 4, CoordinateSystem: "kle-unit", Bounds: boundsFor(keys), Keys: keys}
	set := DiskSet{
		Profile: Profile{
			Version: 1, ProfileID: "preset-" + spec.name, Name: spec.title,
			Description: "Bundled KeyGhost preset. You can edit bindings.json and colors.json after selecting it.",
			Generator:   "keyghost", GeneratedAt: time.Now().Format(time.RFC3339),
			Source:      Source{Type: "preset", Path: "preset:" + spec.name},
			Files:       Files{Layout: "./layout.json", Bindings: "./bindings.json", Colors: "./colors.json", Effects: "./effects.json"},
			MergePolicy: MergePolicy{InlineOverridesFiles: true},
		},
		Layout:  LayoutFile{Version: 1, Matrix: matrix, Layout: layoutSpec},
		Binding: BindingsFile{Version: 1, Entries: bindings},
		Colors:  ColorsFile{Version: 1, KeyGroups: keyGroups, Colors: DefaultColors()},
		Effects: EffectsFile{Version: 1, Effects: DefaultEffects()},
	}
	full := set.Profile
	full.Matrix = set.Layout.Matrix
	full.Layout = set.Layout.Layout
	full.Bindings = set.Binding
	full.Colors = set.Colors
	full.Effects = set.Effects
	full.applyDefaults()
	if err := full.Validate(); err != nil {
		return DiskSet{}, err
	}
	return set, nil
}

func loadPresetDiskSet(name string) (DiskSet, bool, error) {
	presetName := normalizePresetName(name)
	dir, ok := bundledPresetDir(presetName)
	if !ok {
		return DiskSet{}, false, nil
	}
	set, err := loadDiskSetFromDir(dir)
	if err != nil {
		return DiskSet{}, true, err
	}
	return set, true, nil
}

func normalizePresetName(name string) string {
	switch strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), "%") {
	case "tkl":
		return "80"
	case "full":
		return "100"
	default:
		return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), "%")
	}
}

func bundledPresetDir(name string) (string, bool) {
	switch name {
	case "60", "80", "100":
	default:
		return "", false
	}
	rel := filepath.Join("profiles", "presets", name)
	if _, err := os.Stat(filepath.Join(rel, "profile.json")); err == nil {
		return rel, true
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", false
	}
	for {
		candidate := filepath.Join(wd, rel)
		if _, err := os.Stat(filepath.Join(candidate, "profile.json")); err == nil {
			return candidate, true
		}
		parent := filepath.Dir(wd)
		if parent == wd {
			return "", false
		}
		wd = parent
	}
}

func loadDiskSetFromDir(dir string) (DiskSet, error) {
	var set DiskSet
	if err := readJSON(filepath.Join(dir, "profile.json"), &set.Profile); err != nil {
		return DiskSet{}, fmt.Errorf("load preset profile: %w", err)
	}
	if err := readJSON(filepath.Join(dir, "layout.json"), &set.Layout); err != nil {
		return DiskSet{}, fmt.Errorf("load preset layout: %w", err)
	}
	if err := readJSON(filepath.Join(dir, "bindings.json"), &set.Binding); err != nil {
		return DiskSet{}, fmt.Errorf("load preset bindings: %w", err)
	}
	if err := readJSON(filepath.Join(dir, "colors.json"), &set.Colors); err != nil {
		return DiskSet{}, fmt.Errorf("load preset colors: %w", err)
	}
	if err := readJSON(filepath.Join(dir, "effects.json"), &set.Effects); err != nil {
		return DiskSet{}, fmt.Errorf("load preset effects: %w", err)
	}
	full := set.Profile
	full.Matrix = set.Layout.Matrix
	full.Layout = set.Layout.Layout
	full.Bindings = set.Binding
	full.Colors = set.Colors
	full.Effects = set.Effects
	full.applyDefaults()
	if err := full.Validate(); err != nil {
		return DiskSet{}, err
	}
	return set, nil
}

func generatePresetFromBundledVIA(name string) (DiskSet, bool, error) {
	presetName := normalizePresetName(name)
	path, ok := bundledPresetVIAPath(presetName)
	if !ok {
		return DiskSet{}, false, nil
	}
	set, err := GenerateFromVIA(path)
	if err != nil {
		return DiskSet{}, true, err
	}
	set.Profile.ProfileID = "preset-" + presetName
	set.Profile.Name = presetTitle(presetName, set.Profile.Name)
	set.Profile.Description = "Built-in NuPhy VIA preset. Physical layout comes from the bundled VIA JSON; labels and input bindings are editable."
	set.Profile.Source.Type = "preset-via"
	set.Profile.Source.Path = filepath.ToSlash(path)
	applyPresetBindings(&set, presetName)
	full := set.Profile
	full.Matrix = set.Layout.Matrix
	full.Layout = set.Layout.Layout
	full.Bindings = set.Binding
	full.Colors = set.Colors
	full.Effects = set.Effects
	full.applyDefaults()
	if err := full.Validate(); err != nil {
		return DiskSet{}, true, err
	}
	return set, true, nil
}

func bundledPresetVIAPath(name string) (string, bool) {
	files := map[string]string{
		"60":   filepath.Join("docs", "nuphy-air60-v2-via.json"),
		"80":   filepath.Join("docs", "nuphy-air75-v2-via3.json"),
		"tkl":  filepath.Join("docs", "nuphy-air75-v2-via3.json"),
		"100":  filepath.Join("docs", "nuphy-air96-v2-via3.json"),
		"full": filepath.Join("docs", "nuphy-air96-v2-via3.json"),
	}
	file, ok := files[name]
	if !ok {
		return "", false
	}
	if _, err := os.Stat(file); err == nil {
		return file, true
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", false
	}
	for {
		candidate := filepath.Join(wd, file)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, true
		}
		parent := filepath.Dir(wd)
		if parent == wd {
			return "", false
		}
		wd = parent
	}
}

func presetTitle(name, fallback string) string {
	switch name {
	case "60":
		return "NuPhy Air60 V2"
	case "80", "tkl":
		return "NuPhy Air75 V2"
	case "100", "full":
		return "NuPhy Air96 V2"
	default:
		return fallback
	}
}

func applyPresetBindings(set *DiskSet, presetName string) {
	labels := presetLabels(presetName)
	keys := append([]Key(nil), set.Layout.Layout.Keys...)
	sortKeysForBinding(keys)
	for i, key := range keys {
		if i >= len(labels) {
			continue
		}
		item := labels[i]
		if item.label == "" {
			continue
		}
		set.Binding.Entries[key.ID] = presetBinding(item)
		set.Colors.KeyGroups[key.ID] = item.group
	}
}

func sortKeysForBinding(keys []Key) {
	sort.SliceStable(keys, func(i, j int) bool {
		if keys[i].Y == keys[j].Y {
			return keys[i].X < keys[j].X
		}
		return keys[i].Y < keys[j].Y
	})
}

func presetLabels(name string) []presetKey {
	switch strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), "%") {
	case "60":
		return nuphyAir60Labels()
	case "80", "tkl":
		return nuphyAir75Labels()
	case "100", "full":
		return nuphyAir96Labels()
	default:
		return nil
	}
}

func nuphyAir60Labels() []presetKey {
	return appendRows(
		labelRow(pk("Esc", "Escape", "accent"), pk("1", "Digit1", "alpha"), pk("2", "Digit2", "alpha"), pk("3", "Digit3", "alpha"), pk("4", "Digit4", "alpha"), pk("5", "Digit5", "alpha"), pk("6", "Digit6", "alpha"), pk("7", "Digit7", "alpha"), pk("8", "Digit8", "alpha"), pk("9", "Digit9", "alpha"), pk("0", "Digit0", "alpha"), pk("-", "Minus", "alpha"), pk("=", "Equal", "alpha"), pk("Backspace", "Backspace", "any")),
		labelRow(pk("Tab", "Tab", "any"), pk("Q", "KeyQ", "alpha"), pk("W", "KeyW", "alpha"), pk("E", "KeyE", "alpha"), pk("R", "KeyR", "alpha"), pk("T", "KeyT", "alpha"), pk("Y", "KeyY", "alpha"), pk("U", "KeyU", "alpha"), pk("I", "KeyI", "alpha"), pk("O", "KeyO", "alpha"), pk("P", "KeyP", "alpha"), pk("[", "BracketLeft", "alpha"), pk("]", "BracketRight", "alpha"), pk("\\", "Backslash", "alpha")),
		labelRow(pk("Caps", "CapsLock", "any"), pk("A", "KeyA", "alpha"), pk("S", "KeyS", "alpha"), pk("D", "KeyD", "alpha"), pk("F", "KeyF", "alpha"), pk("G", "KeyG", "alpha"), pk("H", "KeyH", "alpha"), pk("J", "KeyJ", "alpha"), pk("K", "KeyK", "alpha"), pk("L", "KeyL", "alpha"), pk(";", "Semicolon", "alpha"), pk("'", "Quote", "alpha"), pk("Return", "Enter", "danger")),
		labelRow(pk("Shift", "ShiftLeft", "any"), pk("Z", "KeyZ", "alpha"), pk("X", "KeyX", "alpha"), pk("C", "KeyC", "alpha"), pk("V", "KeyV", "alpha"), pk("B", "KeyB", "alpha"), pk("N", "KeyN", "alpha"), pk("M", "KeyM", "alpha"), pk(",", "Comma", "alpha"), pk(".", "Period", "alpha"), pk("/", "Slash", "alpha"), pk("Shift", "ShiftRight", "any"), pk("↑", "ArrowUp", "any"), pk("Del", "Delete", "any")),
		labelRow(pk("Ctrl", "ControlLeft", "any"), pk("Opt", "AltLeft", "any"), pk("Cmd", "MetaLeft", "any"), pk("Space", "Space", "thumb"), pk("Cmd", "MetaRight", "any"), pk("Fn", "", "any"), pk("←", "ArrowLeft", "any"), pk("↓", "ArrowDown", "any"), pk("→", "ArrowRight", "any")),
	)
}

func nuphyAir75Labels() []presetKey {
	return appendRows(
		labelRow(pk("Esc", "Escape", "accent"), pk("F1", "F1", "any"), pk("F2", "F2", "any"), pk("F3", "F3", "any"), pk("F4", "F4", "any"), pk("F5", "F5", "any"), pk("F6", "F6", "any"), pk("F7", "F7", "any"), pk("F8", "F8", "any"), pk("F9", "F9", "any"), pk("F10", "F10", "any"), pk("F11", "F11", "any"), pk("F12", "F12", "any"), pk("Del", "Delete", "any"), pk("PgUp", "PageUp", "any"), pk("PgDn", "PageDown", "any")),
		labelRow(pk("`", "Backquote", "alpha"), pk("1", "Digit1", "alpha"), pk("2", "Digit2", "alpha"), pk("3", "Digit3", "alpha"), pk("4", "Digit4", "alpha"), pk("5", "Digit5", "alpha"), pk("6", "Digit6", "alpha"), pk("7", "Digit7", "alpha"), pk("8", "Digit8", "alpha"), pk("9", "Digit9", "alpha"), pk("0", "Digit0", "alpha"), pk("-", "Minus", "alpha"), pk("=", "Equal", "alpha"), pk("Backspace", "Backspace", "any"), pk("Home", "Home", "any")),
		labelRow(pk("Tab", "Tab", "any"), pk("Q", "KeyQ", "alpha"), pk("W", "KeyW", "alpha"), pk("E", "KeyE", "alpha"), pk("R", "KeyR", "alpha"), pk("T", "KeyT", "alpha"), pk("Y", "KeyY", "alpha"), pk("U", "KeyU", "alpha"), pk("I", "KeyI", "alpha"), pk("O", "KeyO", "alpha"), pk("P", "KeyP", "alpha"), pk("[", "BracketLeft", "alpha"), pk("]", "BracketRight", "alpha"), pk("\\", "Backslash", "alpha"), pk("End", "End", "any")),
		labelRow(pk("Caps", "CapsLock", "any"), pk("A", "KeyA", "alpha"), pk("S", "KeyS", "alpha"), pk("D", "KeyD", "alpha"), pk("F", "KeyF", "alpha"), pk("G", "KeyG", "alpha"), pk("H", "KeyH", "alpha"), pk("J", "KeyJ", "alpha"), pk("K", "KeyK", "alpha"), pk("L", "KeyL", "alpha"), pk(";", "Semicolon", "alpha"), pk("'", "Quote", "alpha"), pk("Return", "Enter", "danger"), pk("Ins", "Insert", "any")),
		labelRow(pk("Shift", "ShiftLeft", "any"), pk("Z", "KeyZ", "alpha"), pk("X", "KeyX", "alpha"), pk("C", "KeyC", "alpha"), pk("V", "KeyV", "alpha"), pk("B", "KeyB", "alpha"), pk("N", "KeyN", "alpha"), pk("M", "KeyM", "alpha"), pk(",", "Comma", "alpha"), pk(".", "Period", "alpha"), pk("/", "Slash", "alpha"), pk("Shift", "ShiftRight", "any"), pk("↑", "ArrowUp", "any"), pk("Del", "Delete", "any")),
		labelRow(pk("Ctrl", "ControlLeft", "any"), pk("Opt", "AltLeft", "any"), pk("Cmd", "MetaLeft", "any"), pk("Space", "Space", "thumb"), pk("Cmd", "MetaRight", "any"), pk("Fn", "", "any"), pk("←", "ArrowLeft", "any"), pk("↓", "ArrowDown", "any"), pk("→", "ArrowRight", "any"), pk("Menu", "", "any")),
	)
}

func nuphyAir96Labels() []presetKey {
	return appendRows(
		labelRow(pk("Esc", "Escape", "accent"), pk("F1", "F1", "any"), pk("F2", "F2", "any"), pk("F3", "F3", "any"), pk("F4", "F4", "any"), pk("F5", "F5", "any"), pk("F6", "F6", "any"), pk("F7", "F7", "any"), pk("F8", "F8", "any"), pk("F9", "F9", "any"), pk("F10", "F10", "any"), pk("F11", "F11", "any"), pk("F12", "F12", "any"), pk("Prt", "", "any"), pk("Del", "Delete", "any"), pk("Home", "Home", "any"), pk("PgUp", "PageUp", "any"), pk("End", "End", "any"), pk("PgDn", "PageDown", "any")),
		labelRow(pk("`", "Backquote", "alpha"), pk("1", "Digit1", "alpha"), pk("2", "Digit2", "alpha"), pk("3", "Digit3", "alpha"), pk("4", "Digit4", "alpha"), pk("5", "Digit5", "alpha"), pk("6", "Digit6", "alpha"), pk("7", "Digit7", "alpha"), pk("8", "Digit8", "alpha"), pk("9", "Digit9", "alpha"), pk("0", "Digit0", "alpha"), pk("-", "Minus", "alpha"), pk("=", "Equal", "alpha"), pk("Backspace", "Backspace", "any"), pk("Num", "NumLock", "any"), pk("/", "NumpadDivide", "any"), pk("*", "NumpadMultiply", "any"), pk("-", "NumpadSubtract", "any")),
		labelRow(pk("Tab", "Tab", "any"), pk("Q", "KeyQ", "alpha"), pk("W", "KeyW", "alpha"), pk("E", "KeyE", "alpha"), pk("R", "KeyR", "alpha"), pk("T", "KeyT", "alpha"), pk("Y", "KeyY", "alpha"), pk("U", "KeyU", "alpha"), pk("I", "KeyI", "alpha"), pk("O", "KeyO", "alpha"), pk("P", "KeyP", "alpha"), pk("[", "BracketLeft", "alpha"), pk("]", "BracketRight", "alpha"), pk("\\", "Backslash", "alpha"), pk("7", "Numpad7", "any"), pk("8", "Numpad8", "any"), pk("9", "Numpad9", "any"), pk("+", "NumpadAdd", "any")),
		labelRow(pk("Caps", "CapsLock", "any"), pk("A", "KeyA", "alpha"), pk("S", "KeyS", "alpha"), pk("D", "KeyD", "alpha"), pk("F", "KeyF", "alpha"), pk("G", "KeyG", "alpha"), pk("H", "KeyH", "alpha"), pk("J", "KeyJ", "alpha"), pk("K", "KeyK", "alpha"), pk("L", "KeyL", "alpha"), pk(";", "Semicolon", "alpha"), pk("'", "Quote", "alpha"), pk("Return", "Enter", "danger"), pk("4", "Numpad4", "any"), pk("5", "Numpad5", "any"), pk("6", "Numpad6", "any")),
		labelRow(pk("Shift", "ShiftLeft", "any"), pk("Z", "KeyZ", "alpha"), pk("X", "KeyX", "alpha"), pk("C", "KeyC", "alpha"), pk("V", "KeyV", "alpha"), pk("B", "KeyB", "alpha"), pk("N", "KeyN", "alpha"), pk("M", "KeyM", "alpha"), pk(",", "Comma", "alpha"), pk(".", "Period", "alpha"), pk("/", "Slash", "alpha"), pk("Shift", "ShiftRight", "any"), pk("↑", "ArrowUp", "any"), pk("1", "Numpad1", "any"), pk("2", "Numpad2", "any"), pk("3", "Numpad3", "any"), pk("Enter", "NumpadEnter", "danger")),
		labelRow(pk("Ctrl", "ControlLeft", "any"), pk("Opt", "AltLeft", "any"), pk("Cmd", "MetaLeft", "any"), pk("Space", "Space", "thumb"), pk("Cmd", "MetaRight", "any"), pk("Fn", "", "any"), pk("Ctrl", "ControlRight", "any"), pk("←", "ArrowLeft", "any"), pk("↓", "ArrowDown", "any"), pk("→", "ArrowRight", "any"), pk("0", "Numpad0", "any"), pk(".", "NumpadDecimal", "any")),
	)
}

func pk(label, code, group string) presetKey {
	return presetKey{label: label, code: code, group: group, w: 1, h: 1}
}

func labelRow(keys ...presetKey) []presetKey {
	return keys
}

func HostPlatform() string {
	switch runtime.GOOS {
	case "darwin":
		return "macos"
	default:
		return runtime.GOOS
	}
}

func HostInputBackend() string {
	switch HostPlatform() {
	case "macos":
		return "cg-event"
	case "linux":
		return "evdev"
	default:
		return "unknown"
	}
}

type presetSpec struct {
	name  string
	title string
	rows  int
	keys  []presetKey
}

type presetKey struct {
	label string
	code  string
	group string
	x     float64
	y     float64
	w     float64
	h     float64
}

func presetSpecFor(name string) (presetSpec, error) {
	switch strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), "%") {
	case "60":
		return preset60(), nil
	case "80", "tkl":
		return preset80(), nil
	case "100", "full":
		return preset100(), nil
	default:
		return presetSpec{}, fmt.Errorf("unknown preset %q; use 60, 80, or 100", name)
	}
}

func presetBinding(key presetKey) Binding {
	keyCode, ok := keyCodeForCode(key.code)
	inputType := "none"
	interactive := false
	var ptr *int
	if ok {
		inputType = "system"
		interactive = true
		v := keyCode
		ptr = &v
	}
	return Binding{
		DefaultID:   defaultIDForCode(key.code, key.label),
		Label:       key.label,
		Interactive: interactive,
		Input: Input{
			Type:     inputType,
			Platform: HostPlatform(),
			Backend:  HostInputBackend(),
			KeyCode:  ptr,
			Code:     key.code,
		},
	}
}

func defaultIDForCode(code, label string) string {
	if code != "" {
		return slug(code)
	}
	return slug(label)
}

func keyCodeForCode(code string) (int, bool) {
	keycodes := map[string]int{
		"KeyA": 0, "KeyS": 1, "KeyD": 2, "KeyF": 3, "KeyH": 4, "KeyG": 5,
		"KeyZ": 6, "KeyX": 7, "KeyC": 8, "KeyV": 9, "KeyB": 11,
		"KeyQ": 12, "KeyW": 13, "KeyE": 14, "KeyR": 15, "KeyY": 16, "KeyT": 17,
		"Digit1": 18, "Digit2": 19, "Digit3": 20, "Digit4": 21, "Digit6": 22, "Digit5": 23,
		"Equal": 24, "Digit9": 25, "Digit7": 26, "Minus": 27, "Digit8": 28, "Digit0": 29,
		"BracketRight": 30, "KeyO": 31, "KeyU": 32, "BracketLeft": 33, "KeyI": 34, "KeyP": 35,
		"Enter": 36, "KeyL": 37, "KeyJ": 38, "Quote": 39, "KeyK": 40, "Semicolon": 41, "Backslash": 42,
		"Comma": 43, "Slash": 44, "KeyN": 45, "KeyM": 46, "Period": 47,
		"Tab": 48, "Space": 49, "Backquote": 50, "Backspace": 51, "Escape": 53,
		"MetaRight": 54, "MetaLeft": 55, "ShiftLeft": 56, "CapsLock": 57, "AltLeft": 58, "ControlLeft": 59,
		"ShiftRight": 60, "AltRight": 61, "ControlRight": 62,
		"F17": 64, "F18": 79, "F19": 80, "F20": 90,
		"F5": 96, "F6": 97, "F7": 98, "F3": 99, "F8": 100, "F9": 101, "F11": 103,
		"F13": 105, "F16": 106, "F14": 107, "F10": 109, "F12": 111, "F15": 113,
		"Insert": 114, "Home": 115, "PageUp": 116, "Delete": 117, "F4": 118, "End": 119,
		"F2": 120, "PageDown": 121, "F1": 122, "ArrowLeft": 123, "ArrowRight": 124, "ArrowDown": 125, "ArrowUp": 126,
		"NumpadDecimal": 65, "NumpadMultiply": 67, "NumpadAdd": 69, "NumLock": 71, "NumpadDivide": 75, "NumpadEnter": 76,
		"NumpadSubtract": 78, "NumpadEqual": 81, "Numpad0": 82, "Numpad1": 83, "Numpad2": 84, "Numpad3": 85,
		"Numpad4": 86, "Numpad5": 87, "Numpad6": 88, "Numpad7": 89, "Numpad8": 91, "Numpad9": 92,
	}
	v, ok := keycodes[code]
	return v, ok
}

func preset60() presetSpec {
	return presetSpec{name: "60", title: "Default 60%", rows: 5, keys: appendRows(
		row(0, 0,
			k("Esc", "Escape", "accent", 1), k("1", "Digit1", "alpha", 1), k("2", "Digit2", "alpha", 1), k("3", "Digit3", "alpha", 1),
			k("4", "Digit4", "alpha", 1), k("5", "Digit5", "alpha", 1), k("6", "Digit6", "alpha", 1), k("7", "Digit7", "alpha", 1),
			k("8", "Digit8", "alpha", 1), k("9", "Digit9", "alpha", 1), k("0", "Digit0", "alpha", 1), k("-", "Minus", "alpha", 1),
			k("=", "Equal", "alpha", 1), k("Backspace", "Backspace", "any", 2)),
		row(1, 0,
			k("Tab", "Tab", "any", 1.5), k("Q", "KeyQ", "alpha", 1), k("W", "KeyW", "alpha", 1), k("E", "KeyE", "alpha", 1),
			k("R", "KeyR", "alpha", 1), k("T", "KeyT", "alpha", 1), k("Y", "KeyY", "alpha", 1), k("U", "KeyU", "alpha", 1),
			k("I", "KeyI", "alpha", 1), k("O", "KeyO", "alpha", 1), k("P", "KeyP", "alpha", 1), k("[", "BracketLeft", "alpha", 1),
			k("]", "BracketRight", "alpha", 1), k("\\", "Backslash", "alpha", 1.5)),
		row(2, 0,
			k("Caps", "CapsLock", "any", 1.75), k("A", "KeyA", "alpha", 1), k("S", "KeyS", "alpha", 1), k("D", "KeyD", "alpha", 1),
			k("F", "KeyF", "alpha", 1), k("G", "KeyG", "alpha", 1), k("H", "KeyH", "alpha", 1), k("J", "KeyJ", "alpha", 1),
			k("K", "KeyK", "alpha", 1), k("L", "KeyL", "alpha", 1), k(";", "Semicolon", "alpha", 1), k("'", "Quote", "alpha", 1),
			k("Return", "Enter", "danger", 2.25)),
		row(3, 0,
			k("Shift", "ShiftLeft", "any", 2.25), k("Z", "KeyZ", "alpha", 1), k("X", "KeyX", "alpha", 1), k("C", "KeyC", "alpha", 1),
			k("V", "KeyV", "alpha", 1), k("B", "KeyB", "alpha", 1), k("N", "KeyN", "alpha", 1), k("M", "KeyM", "alpha", 1),
			k(",", "Comma", "alpha", 1), k(".", "Period", "alpha", 1), k("/", "Slash", "alpha", 1), k("Shift", "ShiftRight", "any", 2.75)),
		row(4, 0,
			k("Ctrl", "ControlLeft", "any", 1.25), k("Opt", "AltLeft", "any", 1.25), k("Cmd", "MetaLeft", "any", 1.25),
			k("Space", "Space", "thumb", 6.25), k("Cmd", "MetaRight", "any", 1.25), k("Opt", "AltRight", "any", 1.25), k("Ctrl", "ControlRight", "any", 1.25)),
	)}
}

func preset80() presetSpec {
	base := appendRows(
		row(0, 0, k("Esc", "Escape", "accent", 1), gap(0.5), k("F1", "F1", "any", 1), k("F2", "F2", "any", 1), k("F3", "F3", "any", 1), k("F4", "F4", "any", 1), gap(0.5), k("F5", "F5", "any", 1), k("F6", "F6", "any", 1), k("F7", "F7", "any", 1), k("F8", "F8", "any", 1), gap(0.5), k("F9", "F9", "any", 1), k("F10", "F10", "any", 1), k("F11", "F11", "any", 1), k("F12", "F12", "any", 1), gap(0.5), k("Ins", "Insert", "any", 1), k("Home", "Home", "any", 1), k("PgUp", "PageUp", "any", 1)),
		row(1, 0, k("`", "Backquote", "alpha", 1), k("1", "Digit1", "alpha", 1), k("2", "Digit2", "alpha", 1), k("3", "Digit3", "alpha", 1), k("4", "Digit4", "alpha", 1), k("5", "Digit5", "alpha", 1), k("6", "Digit6", "alpha", 1), k("7", "Digit7", "alpha", 1), k("8", "Digit8", "alpha", 1), k("9", "Digit9", "alpha", 1), k("0", "Digit0", "alpha", 1), k("-", "Minus", "alpha", 1), k("=", "Equal", "alpha", 1), k("Backspace", "Backspace", "any", 2), gap(0.5), k("Del", "Delete", "any", 1), k("End", "End", "any", 1), k("PgDn", "PageDown", "any", 1)),
		row(2, 0, k("Tab", "Tab", "any", 1.5), k("Q", "KeyQ", "alpha", 1), k("W", "KeyW", "alpha", 1), k("E", "KeyE", "alpha", 1), k("R", "KeyR", "alpha", 1), k("T", "KeyT", "alpha", 1), k("Y", "KeyY", "alpha", 1), k("U", "KeyU", "alpha", 1), k("I", "KeyI", "alpha", 1), k("O", "KeyO", "alpha", 1), k("P", "KeyP", "alpha", 1), k("[", "BracketLeft", "alpha", 1), k("]", "BracketRight", "alpha", 1), k("\\", "Backslash", "alpha", 1.5)),
		row(3, 0, k("Caps", "CapsLock", "any", 1.75), k("A", "KeyA", "alpha", 1), k("S", "KeyS", "alpha", 1), k("D", "KeyD", "alpha", 1), k("F", "KeyF", "alpha", 1), k("G", "KeyG", "alpha", 1), k("H", "KeyH", "alpha", 1), k("J", "KeyJ", "alpha", 1), k("K", "KeyK", "alpha", 1), k("L", "KeyL", "alpha", 1), k(";", "Semicolon", "alpha", 1), k("'", "Quote", "alpha", 1), k("Return", "Enter", "danger", 2.25)),
		row(4, 0, k("Shift", "ShiftLeft", "any", 2.25), k("Z", "KeyZ", "alpha", 1), k("X", "KeyX", "alpha", 1), k("C", "KeyC", "alpha", 1), k("V", "KeyV", "alpha", 1), k("B", "KeyB", "alpha", 1), k("N", "KeyN", "alpha", 1), k("M", "KeyM", "alpha", 1), k(",", "Comma", "alpha", 1), k(".", "Period", "alpha", 1), k("/", "Slash", "alpha", 1), k("Shift", "ShiftRight", "any", 2.75), gap(1.5), k("↑", "ArrowUp", "any", 1)),
		row(5, 0, k("Ctrl", "ControlLeft", "any", 1.25), k("Opt", "AltLeft", "any", 1.25), k("Cmd", "MetaLeft", "any", 1.25), k("Space", "Space", "thumb", 6.25), k("Cmd", "MetaRight", "any", 1.25), k("Opt", "AltRight", "any", 1.25), k("Ctrl", "ControlRight", "any", 1.25), gap(0.5), k("←", "ArrowLeft", "any", 1), k("↓", "ArrowDown", "any", 1), k("→", "ArrowRight", "any", 1)),
	)
	return presetSpec{name: "80", title: "Default 80%", rows: 6, keys: base}
}

func preset100() presetSpec {
	keys := append([]presetKey{}, preset80().keys...)
	keys = append(keys,
		at("Num", "NumLock", "any", 19.5, 1, 1), at("/", "NumpadDivide", "any", 20.5, 1, 1), at("*", "NumpadMultiply", "any", 21.5, 1, 1), at("-", "NumpadSubtract", "any", 22.5, 1, 1),
		at("7", "Numpad7", "any", 19.5, 2, 1), at("8", "Numpad8", "any", 20.5, 2, 1), at("9", "Numpad9", "any", 21.5, 2, 1), atH("+", "NumpadAdd", "any", 22.5, 2, 1, 2),
		at("4", "Numpad4", "any", 19.5, 3, 1), at("5", "Numpad5", "any", 20.5, 3, 1), at("6", "Numpad6", "any", 21.5, 3, 1),
		at("1", "Numpad1", "any", 19.5, 4, 1), at("2", "Numpad2", "any", 20.5, 4, 1), at("3", "Numpad3", "any", 21.5, 4, 1), atH("Enter", "NumpadEnter", "danger", 22.5, 4, 1, 2),
		at("0", "Numpad0", "any", 19.5, 5, 2), at(".", "NumpadDecimal", "any", 21.5, 5, 1),
	)
	return presetSpec{name: "100", title: "Default 100%", rows: 6, keys: keys}
}

func k(label, code, group string, w float64) presetKey {
	return presetKey{label: label, code: code, group: group, w: w, h: 1}
}

func gap(w float64) presetKey {
	return presetKey{w: w}
}

func at(label, code, group string, x, y, w float64) presetKey {
	return presetKey{label: label, code: code, group: group, x: x, y: y, w: w, h: 1}
}

func atH(label, code, group string, x, y, w, h float64) presetKey {
	return presetKey{label: label, code: code, group: group, x: x, y: y, w: w, h: h}
}

func row(y, startX float64, items ...presetKey) []presetKey {
	x := startX
	keys := []presetKey{}
	for _, item := range items {
		if item.w == 0 {
			item.w = 1
		}
		if item.h == 0 {
			item.h = 1
		}
		if item.label == "" && item.code == "" {
			x += item.w
			continue
		}
		item.x = x
		item.y = y
		keys = append(keys, item)
		x += item.w
	}
	return keys
}

func appendRows(rows ...[]presetKey) []presetKey {
	total := 0
	for _, row := range rows {
		total += len(row)
	}
	keys := make([]presetKey, 0, total)
	for _, row := range rows {
		keys = append(keys, row...)
	}
	return keys
}

func GenerateFromVIA(path string) (DiskSet, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return DiskSet{}, err
	}
	return generateFromVIAData(data, filepath.Base(path))
}

func generateFromVIAData(data []byte, sourcePath string) (DiskSet, error) {
	var doc viaDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return DiskSet{}, err
	}
	if len(doc.Layouts.Keymap) == 0 {
		return DiskSet{}, fmt.Errorf("via layouts.keymap is required")
	}

	keys := make([]Key, 0, 90)
	bindings := map[string]Binding{}
	keyGroups := map[string]string{}
	usedIDs := map[string]int{}
	for rowIndex, row := range doc.Layouts.Keymap {
		x := 0.0
		y := float64(rowIndex)
		pendingW := 1.0
		pendingH := 1.0
		for itemIndex, raw := range row {
			var obj map[string]float64
			if json.Unmarshal(raw, &obj) == nil && len(obj) > 0 {
				if obj["x"] != 0 {
					x += obj["x"]
				}
				if obj["y"] != 0 {
					y += obj["y"]
				}
				if obj["w"] > 0 {
					pendingW = obj["w"]
				}
				if obj["h"] > 0 {
					pendingH = obj["h"]
				}
				continue
			}
			var matrix string
			if err := json.Unmarshal(raw, &matrix); err != nil {
				continue
			}
			id := uniqueID(matrixID(matrix), usedIDs)
			keys = append(keys, Key{
				ID: id, Matrix: matrix, X: x, Y: y, W: pendingW, H: pendingH,
				Source:  KeySource{Type: "via-layout-keymap", RowIndex: rowIndex, ItemIndex: itemIndex},
				Enabled: true, Visible: true,
			})
			bindings[id] = Binding{
				Label:       "",
				Interactive: false,
				Input:       Input{Type: "none", Platform: HostPlatform(), Backend: HostInputBackend(), KeyCode: nil, Code: ""},
			}
			keyGroups[id] = "any"
			x += pendingW
			pendingW = 1
			pendingH = 1
		}
	}

	name := doc.Name
	if name == "" {
		name = strings.TrimSuffix(sourcePath, filepath.Ext(sourcePath))
	}
	profileID := slug(name)
	if profileID == "" {
		profileID = "profile"
	}
	source := Source{
		Type: "via", Path: sourcePath,
		VendorID: normalizeHex(doc.VendorID), ProductID: normalizeHex(doc.ProductID),
		Hash: "sha256:" + sha256Hex(data),
	}
	layoutSpec := LayoutSpec{Unit: 4, CoordinateSystem: "kle-unit", Bounds: boundsFor(keys), Keys: keys}
	matrix := Matrix{Rows: doc.Matrix.Rows, Cols: doc.Matrix.Cols}
	if matrix.Rows == 0 || matrix.Cols == 0 {
		matrix = inferMatrix(keys)
	}
	set := DiskSet{
		Profile: Profile{
			Version: 1, ProfileID: profileID, Name: name,
			Description: "Generated from VIA JSON. Layout, labels, input bindings, colors, and effects are split into separate files.",
			Generator:   "keyghost", GeneratedAt: time.Now().Format(time.RFC3339),
			Source:      source,
			Files:       Files{Layout: "./layout.json", Bindings: "./bindings.json", Colors: "./colors.json", Effects: "./effects.json"},
			MergePolicy: MergePolicy{InlineOverridesFiles: true},
		},
		Layout:  LayoutFile{Version: 1, Matrix: matrix, Layout: layoutSpec},
		Binding: BindingsFile{Version: 1, Entries: bindings},
		Colors:  ColorsFile{Version: 1, KeyGroups: keyGroups, Colors: ImportDefaultColors()},
		Effects: EffectsFile{Version: 1, Effects: DefaultEffects()},
	}
	full := set.Profile
	full.Matrix = set.Layout.Matrix
	full.Layout = set.Layout.Layout
	full.Bindings = set.Binding
	full.Colors = set.Colors
	full.Effects = set.Effects
	full.applyDefaults()
	if err := full.Validate(); err != nil {
		return DiskSet{}, err
	}
	return set, nil
}

func DefaultColors() Colors {
	return Colors{
		Defaults: ColorSpec{
			Fg: "#5f6365", Bg: "#d8d8d5", Border: "#9b9d99",
			PressedFg: "#111111", PressedBg: "#f0c02d", PressedBorder: "#d39a08",
		},
		Groups: map[string]ColorSpec{
			"any":    {Fg: "#e4e1dc", Bg: "#53575a", Border: "#383b3d"},
			"alpha":  {Fg: "#5f6365", Bg: "#d8d8d5", Border: "#9b9d99"},
			"thumb":  {Fg: "#4a3510", Bg: "#e4ad1f", Border: "#c88e06"},
			"accent": {Fg: "#eafff3", Bg: "#35c5a1", Border: "#159579"},
			"danger": {Fg: "#fff3ed", Bg: "#e4563f", Border: "#b83c2b"},
		},
		Keys: map[string]ColorSpec{},
	}
}

func ImportDefaultColors() Colors {
	return Colors{
		Defaults: ColorSpec{
			Fg: "#9b9d99", Bg: "#53575a", Border: "#9b9d99",
			PressedFg: "#9b9d99", PressedBg: "", PressedBorder: "#9b9d99",
		},
		Groups: map[string]ColorSpec{
			"any": {Fg: "#9b9d99", Bg: "#53575a", Border: "#9b9d99"},
		},
		Keys: map[string]ColorSpec{},
	}
}

func StaticThemeNames() []string {
	return []string{"default", "dark", "nuphy-gray", "import-neutral"}
}

func StaticTheme(name string) (Colors, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "default", "nuphy":
		return DefaultColors(), true
	case "import-neutral", "neutral":
		return ImportDefaultColors(), true
	case "nuphy-gray":
		return Colors{
			Defaults: ColorSpec{
				Fg: "#d9d6d1", Bg: "#53575a", Border: "#383b3d",
				PressedFg: "#111111", PressedBg: "#f0c02d", PressedBorder: "#d39a08",
			},
			Groups: map[string]ColorSpec{
				"any":    {Fg: "#e4e1dc", Bg: "#53575a", Border: "#383b3d"},
				"alpha":  {Fg: "#5f6365", Bg: "#d8d8d5", Border: "#9b9d99"},
				"thumb":  {Fg: "#4a3510", Bg: "#e4ad1f", Border: "#c88e06"},
				"accent": {Fg: "#eafff3", Bg: "#35c5a1", Border: "#159579"},
				"danger": {Fg: "#fff3ed", Bg: "#e4563f", Border: "#b83c2b"},
			},
			Keys: map[string]ColorSpec{},
		}, true
	case "dark":
		return Colors{
			Defaults: ColorSpec{
				Fg: "#cdd6f4", Bg: "#1e1e2e", Border: "#6c7086",
				PressedFg: "#11111b", PressedBg: "#f5c2e7", PressedBorder: "#f5c2e7",
			},
			Groups: map[string]ColorSpec{
				"any":    {Fg: "#cdd6f4", Bg: "#1e1e2e", Border: "#6c7086"},
				"alpha":  {Fg: "#a6e3a1", Bg: "#1e1e2e", Border: "#74c7ec"},
				"thumb":  {Fg: "#f9e2af", Bg: "#313244", Border: "#f9e2af"},
				"accent": {Fg: "#94e2d5", Bg: "#313244", Border: "#94e2d5"},
				"danger": {Fg: "#f38ba8", Bg: "#313244", Border: "#f38ba8"},
			},
			Keys: map[string]ColorSpec{},
		}, true
	default:
		return Colors{}, false
	}
}

func LoadStaticTheme(name string) (Colors, error) {
	name = normalizeThemeName(name)
	if name == "" || name == "default" {
		return Colors{}, fmt.Errorf("default static theme is profile-local")
	}
	if colors, ok, err := loadStaticThemeFile(name); ok || err != nil {
		return colors, err
	}
	if colors, ok := StaticTheme(name); ok {
		return colors, nil
	}
	return Colors{}, fmt.Errorf("unknown static theme %q", name)
}

func loadStaticThemeFile(name string) (Colors, bool, error) {
	dir, err := StaticThemesDir()
	if err != nil {
		return Colors{}, false, err
	}
	path := filepath.Join(dir, name+".json")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return Colors{}, false, nil
	} else if err != nil {
		return Colors{}, false, err
	}
	var file ColorsFile
	if err := readJSON(path, &file); err != nil {
		return Colors{}, true, err
	}
	if err := validateThemeFileMeta(name, "static", file.Name, file.Type); err != nil {
		return Colors{}, false, nil
	}
	return file.Colors, true, nil
}

func ListStaticThemes() ([]ThemeEntry, error) {
	return listThemeEntries("static", StaticThemeNames())
}

func DefaultEffects() Effects {
	return Effects{
		Enabled: false, Active: "static", Priority: "pressed-over-effect",
		Presets: map[string]json.RawMessage{"static": json.RawMessage(`{"type":"static"}`)},
	}
}

func EffectPresetNames() []string {
	return []string{"static", "reactive", "breathing", "wave", "rainbow"}
}

func DynamicThemeNames() []string {
	return []string{"default", "static", "reactive", "breathing", "wave", "rainbow"}
}

func SupportedEffectName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "static", "reactive", "breathing", "wave", "rainbow":
		return true
	default:
		return false
	}
}

func EffectPreset(name string) (Effects, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "static":
		return DefaultEffects(), true
	case "reactive":
		return Effects{
			Enabled: true, Active: "reactive", Priority: "effect-over-pressed",
			Presets: map[string]json.RawMessage{
				"static":   json.RawMessage(`{"type":"static"}`),
				"reactive": json.RawMessage(`{"type":"reactive","durationMs":300,"pressedFg":"#111111","pressedBg":"#f0c02d","pressedBorder":"#d39a08"}`),
			},
		}, true
	case "breathing":
		return Effects{
			Enabled: true, Active: "breathing", Priority: "pressed-over-effect",
			Presets: map[string]json.RawMessage{
				"static":    json.RawMessage(`{"type":"static"}`),
				"breathing": json.RawMessage(`{"type":"breathing","speed":0.8,"colors":["#53575a","#35c5a1"]}`),
			},
		}, true
	case "wave":
		return Effects{
			Enabled: true, Active: "wave", Priority: "pressed-over-effect",
			Presets: map[string]json.RawMessage{
				"static": json.RawMessage(`{"type":"static"}`),
				"wave":   json.RawMessage(`{"type":"wave","direction":"left-to-right","speed":1.0,"colors":["#35c5a1","#e4ad1f","#e4563f"]}`),
			},
		}, true
	case "rainbow":
		return Effects{
			Enabled: true, Active: "rainbow", Priority: "pressed-over-effect",
			Presets: map[string]json.RawMessage{
				"static":  json.RawMessage(`{"type":"static"}`),
				"rainbow": json.RawMessage(`{"type":"rainbow","direction":"left-to-right","speed":1.0}`),
			},
		}, true
	default:
		return Effects{}, false
	}
}

func DynamicTheme(name string) (Effects, bool) {
	switch normalizeThemeName(name) {
	case "default":
		return DefaultEffects(), true
	default:
		return EffectPreset(name)
	}
}

func LoadDynamicTheme(name string) (Effects, error) {
	name = normalizeThemeName(name)
	if name == "" || name == "default" {
		return Effects{}, fmt.Errorf("default dynamic theme is profile-local")
	}
	if effects, ok, err := loadDynamicThemeFile(name); ok || err != nil {
		return effects, err
	}
	if effects, ok := DynamicTheme(name); ok {
		return effects, nil
	}
	return Effects{}, fmt.Errorf("unknown dynamic theme %q", name)
}

func loadDynamicThemeFile(name string) (Effects, bool, error) {
	dir, err := DynamicThemesDir()
	if err != nil {
		return Effects{}, false, err
	}
	path := filepath.Join(dir, name+".json")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return Effects{}, false, nil
	} else if err != nil {
		return Effects{}, false, err
	}
	var file EffectsFile
	if err := readJSON(path, &file); err != nil {
		return Effects{}, true, err
	}
	if err := validateThemeFileMeta(name, "dynamic", file.Name, file.Type); err != nil {
		return Effects{}, false, nil
	}
	return file.Effects, true, nil
}

func ListDynamicThemes() ([]ThemeEntry, error) {
	return listThemeEntries("dynamic", DynamicThemeNames())
}

func listThemeEntries(kind string, builtIn []string) ([]ThemeEntry, error) {
	seen := map[string]bool{}
	out := []ThemeEntry{}
	for _, name := range builtIn {
		name = normalizeThemeName(name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, ThemeEntry{Name: name, BuiltIn: true})
	}
	var dir string
	var err error
	switch kind {
	case "static":
		dir, err = StaticThemesDir()
	case "dynamic":
		dir, err = DynamicThemesDir()
	default:
		return nil, fmt.Errorf("unsupported theme kind %q", kind)
	}
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		name := normalizeThemeName(strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())))
		if name == "" {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if !validThemeFileForList(path, kind, name) {
			continue
		}
		if seen[name] {
			for i := range out {
				if out[i].Name == name {
					out[i].Path = path
					out[i].BuiltIn = false
					break
				}
			}
			continue
		}
		seen[name] = true
		out = append(out, ThemeEntry{Name: name, Path: path})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Name == "default" {
			return true
		}
		if out[j].Name == "default" {
			return false
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func validThemeFileForList(path, kind, name string) bool {
	switch kind {
	case "static":
		var file ColorsFile
		if err := readJSON(path, &file); err != nil {
			return false
		}
		return validateThemeFileMeta(name, "static", file.Name, file.Type) == nil
	case "dynamic":
		var file EffectsFile
		if err := readJSON(path, &file); err != nil {
			return false
		}
		return validateThemeFileMeta(name, "dynamic", file.Name, file.Type) == nil
	default:
		return false
	}
}

func validateThemeFileMeta(fileName, wantType, gotName, gotType string) error {
	if normalizeThemeName(gotName) != normalizeThemeName(fileName) {
		return fmt.Errorf("theme name %q must match filename %q", gotName, fileName)
	}
	if normalizeThemeName(gotType) != normalizeThemeName(wantType) {
		return fmt.Errorf("theme type %q must be %q", gotType, wantType)
	}
	return nil
}

func normalizeThemeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

type viaDoc struct {
	Name      string `json:"name"`
	VendorID  any    `json:"vendorId"`
	ProductID any    `json:"productId"`
	Matrix    Matrix `json:"matrix"`
	Layouts   struct {
		Keymap [][]json.RawMessage `json:"keymap"`
	} `json:"layouts"`
}

func matrixID(matrix string) string {
	parts := strings.Split(matrix, ",")
	if len(parts) != 2 {
		return slug("m-" + matrix)
	}
	return "m" + strings.TrimSpace(parts[0]) + "_" + strings.TrimSpace(parts[1])
}

func uniqueID(base string, used map[string]int) string {
	if base == "" {
		base = "key"
	}
	used[base]++
	if used[base] == 1 {
		return base
	}
	return fmt.Sprintf("%s_%d", base, used[base])
}

func boundsFor(keys []Key) *Bounds {
	if len(keys) == 0 {
		return nil
	}
	minX, minY := keys[0].X, keys[0].Y
	maxX, maxY := keys[0].X+keys[0].W, keys[0].Y+keys[0].H
	for _, key := range keys[1:] {
		if key.X < minX {
			minX = key.X
		}
		if key.Y < minY {
			minY = key.Y
		}
		if key.X+key.W > maxX {
			maxX = key.X + key.W
		}
		if key.Y+key.H > maxY {
			maxY = key.Y + key.H
		}
	}
	return &Bounds{X: minX, Y: minY, W: maxX - minX, H: maxY - minY}
}

func inferMatrix(keys []Key) Matrix {
	maxRow, maxCol := -1, -1
	for _, key := range keys {
		parts := strings.Split(key.Matrix, ",")
		if len(parts) != 2 {
			continue
		}
		row, rowErr := strconv.Atoi(parts[0])
		col, colErr := strconv.Atoi(parts[1])
		if rowErr == nil && row > maxRow {
			maxRow = row
		}
		if colErr == nil && col > maxCol {
			maxCol = col
		}
	}
	return Matrix{Rows: maxRow + 1, Cols: maxCol + 1}
}

func normalizeHex(v any) string {
	switch value := v.(type) {
	case string:
		if value == "" {
			return ""
		}
		if strings.HasPrefix(value, "0x") || strings.HasPrefix(value, "0X") {
			return "0x" + strings.ToUpper(value[2:])
		}
		return value
	case float64:
		return fmt.Sprintf("0x%04X", int(value))
	case json.Number:
		n, _ := strconv.Atoi(value.String())
		return fmt.Sprintf("0x%04X", n)
	default:
		return ""
	}
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}
