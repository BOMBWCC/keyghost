package profile

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadRuntimeRequiresSelectionWithoutActiveProfile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	if _, _, err := LoadRuntime(""); !errors.Is(err, ErrSelectRequired) {
		t.Fatalf("expected select required, got %v", err)
	}
}

func TestLoadSplitProfile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "profile.json"), `{
		"version": 1,
		"profileId": "test",
		"name": "Test",
		"generator": "keyghost",
		"source": {"type": "test", "path": ""},
		"files": {
			"layout": "./layout.json",
			"bindings": "./bindings.json",
			"colors": "./colors.json",
			"effects": "./effects.json"
		}
	}`)
	writeFile(t, filepath.Join(dir, "layout.json"), `{
		"version": 1,
		"matrix": {"rows": 1, "cols": 2},
		"layout": {
			"unit": 4,
			"coordinateSystem": "kle-unit",
			"keys": [
				{"id": "m0_0", "matrix": "0,0", "x": 0, "y": 0, "w": 1, "h": 1, "enabled": true, "visible": true},
				{"id": "m0_1", "matrix": "0,1", "x": 1, "y": 0, "w": 1, "h": 1, "enabled": true, "visible": false}
			]
		}
	}`)
	writeFile(t, filepath.Join(dir, "bindings.json"), `{
		"version": 1,
		"bindings": {
			"m0_0": {
				"label": "A",
				"interactive": true,
				"input": {"type": "system", "platform": "macos", "backend": "cg-event", "keyCode": 0, "code": "KeyA"}
			},
			"m0_1": {
				"label": "B",
				"interactive": true,
				"input": {"type": "system", "platform": "macos", "backend": "cg-event", "keyCode": 11, "code": "KeyB"}
			}
		}
	}`)
	writeFile(t, filepath.Join(dir, "colors.json"), `{
		"version": 1,
		"keyGroups": {"m0_0": "alpha"},
		"colors": {
			"defaults": {"fg": "#000000", "bg": "#ffffff", "border": "#111111", "pressedBg": "#222222"},
			"groups": {"alpha": {"fg": "#333333"}},
			"keys": {"m0_0": {"border": "#444444"}}
		}
	}`)
	writeFile(t, filepath.Join(dir, "effects.json"), `{
		"version": 1,
		"effects": {"enabled": false, "active": "static", "priority": "pressed-over-effect", "presets": {"static": {"type": "static"}}}
	}`)

	p, err := LoadFile(filepath.Join(dir, "profile.json"))
	if err != nil {
		t.Fatalf("load split profile: %v", err)
	}
	if p.ProfileID != "test" || p.Matrix.Rows != 1 || len(p.Layout.Keys) != 2 {
		t.Fatalf("unexpected profile: %#v", p)
	}
	binding := p.BindingFor("m0_0")
	if binding.Label != "A" || binding.Input.KeyCode == nil || *binding.Input.KeyCode != 0 {
		t.Fatalf("unexpected binding: %#v", binding)
	}
	if p.Layout.Keys[1].Visible {
		t.Fatalf("expected visible=false to be preserved")
	}
	colors := p.ResolveColors(p.Layout.Keys[0], false)
	if colors.Fg != "#333333" || colors.Border != "#444444" || colors.Bg != "#ffffff" {
		t.Fatalf("unexpected resolved colors: %#v", colors)
	}
}

func TestSaveSplitWithBackupOverwritesFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.json")
	if err := os.WriteFile(path, []byte(`{"old":true}`), 0o644); err != nil {
		t.Fatal(err)
	}

	set := validDiskSet()
	if err := SaveSplitWithBackup(path, set); err != nil {
		t.Fatalf("save split: %v", err)
	}
	if _, err := LoadFile(path); err != nil {
		t.Fatalf("expected saved split profile to load: %v", err)
	}
	backup, err := os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if string(backup) != `{"old":true}` {
		t.Fatalf("unexpected backup: %s", backup)
	}
}

func TestGenerateFromVIAProducesPhysicalOnlySplitProfile(t *testing.T) {
	set, err := GenerateFromVIA("../../docs/nuphy-air75-v2-via3.json")
	if err != nil {
		t.Fatalf("generate via profile: %v", err)
	}
	if set.Profile.Version != 1 || set.Profile.Source.Type != "via" {
		t.Fatalf("unexpected profile source: %#v", set.Profile.Source)
	}
	if set.Layout.Matrix.Rows != 6 || set.Layout.Matrix.Cols != 17 {
		t.Fatalf("expected matrix from VIA JSON, got %#v", set.Layout.Matrix)
	}
	key := findKey(set.Layout.Layout.Keys, "m0_0")
	if key == nil {
		t.Fatalf("expected physical id m0_0")
	}
	if key.Matrix != "0,0" || key.W != 1 || key.H != 1 || !key.Enabled || !key.Visible {
		t.Fatalf("unexpected physical key: %#v", key)
	}
	binding := set.Binding.Entries["m0_0"]
	if binding.Label != "" || binding.Interactive || binding.Input.Type != "none" || binding.Input.KeyCode != nil {
		t.Fatalf("expected empty non-interactive binding, got %#v", binding)
	}
	if _, ok := set.Binding.Entries["esc"]; ok {
		t.Fatalf("did not expect semantic esc binding")
	}
}

func TestGenerateFromVIAAppliesKLEOffsets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "via.json")
	writeFile(t, path, `{
		"name": "Offset Test",
		"vendorId": 1,
		"productId": 2,
		"matrix": {"rows": 1, "cols": 3},
		"layouts": {
			"keymap": [
				["0,0", {"x": 0.5, "w": 2}, "0,1", "0,2"]
			]
		}
	}`)

	set, err := GenerateFromVIA(path)
	if err != nil {
		t.Fatalf("generate via profile: %v", err)
	}
	keys := set.Layout.Layout.Keys
	if len(keys) != 3 {
		t.Fatalf("expected 3 keys, got %d", len(keys))
	}
	if keys[1].ID != "m0_1" || keys[1].X != 1.5 || keys[1].W != 2 {
		t.Fatalf("expected KLE x/w on second key, got %#v", keys[1])
	}
	if keys[2].X != 3.5 {
		t.Fatalf("expected following key x to include wide key, got %#v", keys[2])
	}
}

func TestGeneratePreset80HasUsableBindings(t *testing.T) {
	set, err := GeneratePreset("80")
	if err != nil {
		t.Fatalf("generate preset: %v", err)
	}
	if set.Profile.ProfileID != "preset-80" || set.Profile.Source.Type != "preset-via" {
		t.Fatalf("unexpected preset profile: %#v", set.Profile)
	}
	if set.Profile.GeneratedAt != "2026-06-29T00:00:00+08:00" {
		t.Fatalf("expected checked-in preset file, got generatedAt %q", set.Profile.GeneratedAt)
	}
	if len(set.Layout.Layout.Keys) == 0 {
		t.Fatalf("expected preset keys")
	}
	var foundEsc, foundSpace bool
	for _, binding := range set.Binding.Entries {
		if binding.Label == "Esc" && binding.Input.KeyCode != nil && *binding.Input.KeyCode == 53 && binding.Interactive {
			foundEsc = true
		}
		if binding.Label == "Space" && binding.Input.KeyCode != nil && *binding.Input.KeyCode == 49 && binding.Interactive {
			foundSpace = true
		}
	}
	if !foundEsc || !foundSpace {
		t.Fatalf("expected Esc and Space preset bindings, got %#v", set.Binding.Entries)
	}
}

func TestBundledPreset60MatchesExpectedFunctionLabels(t *testing.T) {
	set, err := GeneratePreset("60")
	if err != nil {
		t.Fatalf("generate preset: %v", err)
	}
	assertPresetLabels(t, set, map[string]string{
		"m0_0":  "Esc",
		"m1_13": "Backspace",
		"m3_13": "Enter",
		"m4_0":  "Left Shift",
		"m4_13": "RShft",
		"m4_15": "↑",
		"m2_14": "Del",
		"m5_0":  "Left Ctrl",
		"m5_1":  "LAlt",
		"m5_2":  "LWin",
		"m5_6":  "Space",
		"m5_9":  "RWin",
		"m5_10": "MO(1)",
		"m5_14": "←",
		"m5_15": "↓",
		"m5_16": "→",
	})
}

func TestBundledPreset80MatchesExpectedRightColumnAndTopRowLabels(t *testing.T) {
	set, err := GeneratePreset("80")
	if err != nil {
		t.Fatalf("generate preset: %v", err)
	}
	assertPresetLabels(t, set, map[string]string{
		"m0_0":  "Esc",
		"m0_1":  "Scr -",
		"m0_2":  "Scr +",
		"m0_3":  "Task",
		"m0_4":  "Srch",
		"m0_5":  "Voice",
		"m0_6":  "Dnt",
		"m0_7":  "Prvs",
		"m0_8":  "Play",
		"m0_9":  "Next",
		"m0_10": "Mute",
		"m0_11": "Vol -",
		"m0_12": "Vol +",
		"m2_14": "Prntr",
		"m0_15": "Ins",
		"m0_14": "Del",
		"m1_16": "PgUp",
		"m2_16": "PgDn",
		"m1_15": "Home",
		"m2_15": "End",
		"m4_14": "↑",
		"m5_13": "←",
		"m5_14": "↓",
		"m5_15": "→",
		"m3_14": "RCtl",
		"m5_10": "MO(1)",
	})
}

func TestBundledPreset100MatchesExpectedRightClusterAndNumpadLabels(t *testing.T) {
	set, err := GeneratePreset("100")
	if err != nil {
		t.Fatalf("generate preset: %v", err)
	}
	assertPresetLabels(t, set, map[string]string{
		"m0_0":  "Esc",
		"m0_2":  "Scr -",
		"m0_3":  "Scr +",
		"m0_4":  "Mc Tsk",
		"m0_5":  "Mc Src",
		"m0_6":  "Mc Vc",
		"m0_7":  "Prnt W",
		"m0_8":  "Prvs",
		"m0_9":  "Play",
		"m0_10": "Next",
		"m0_11": "Mute",
		"m0_12": "Vol -",
		"m0_13": "Vol +",
		"m0_14": "Sd Lgh",
		"m2_14": "Del",
		"m1_15": "Home",
		"m2_15": "End",
		"m1_16": "PgUp",
		"m2_16": "PgDn",
		"m1_17": "N.Lck",
		"m1_18": "÷",
		"m1_19": "×",
		"m1_20": "-",
		"m2_17": "7",
		"m2_18": "8",
		"m2_19": "9",
		"m2_20": "+",
		"m4_15": "↑",
		"m4_20": "N.Ent",
		"m5_14": "←",
		"m5_15": "↓",
		"m5_16": "→",
		"m5_17": "0",
	})
}

func TestBundledPreset100UsesTallNumpadKeys(t *testing.T) {
	set, err := GeneratePreset("100")
	if err != nil {
		t.Fatalf("generate preset: %v", err)
	}
	assertKeyHeightForLabel(t, set, "+", 2)
	assertKeyHeightForLabel(t, set, "N.Ent", 2)
}

func TestGeneratePresetRejectsUnknownName(t *testing.T) {
	if _, err := GeneratePreset("alice"); err == nil {
		t.Fatalf("expected unknown preset error")
	}
}

func TestInitDefaultProfilesAndLoadActiveProfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	written, err := InitDefaultProfiles(false)
	if err != nil {
		t.Fatalf("init defaults: %v", err)
	}
	if len(written) != 3 {
		t.Fatalf("expected 3 default profiles, got %#v", written)
	}
	if err := SetActiveProfile("NuPhy-Air75-V2"); err != nil {
		t.Fatalf("set active: %v", err)
	}
	loaded, path, err := LoadRuntime("")
	if err != nil {
		t.Fatalf("load active: %v", err)
	}
	if loaded.Name != "NuPhy Air75 V2" || filepath.Base(filepath.Dir(path)) != "NuPhy-Air75-V2" {
		t.Fatalf("unexpected active profile %q at %q", loaded.Name, path)
	}
	written, err = InitDefaultProfiles(false)
	if err != nil {
		t.Fatalf("init defaults second run: %v", err)
	}
	if len(written) != 0 {
		t.Fatalf("expected no overwrite by default, got %#v", written)
	}
}

func TestCreateImportedProfileUsesUniqueFolderAndImportColors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	first, _, err := CreateImportedProfile("../../docs/nuphy-air75-v2-via3.json")
	if err != nil {
		t.Fatalf("create import: %v", err)
	}
	second, _, err := CreateImportedProfile("../../docs/nuphy-air75-v2-via3.json")
	if err != nil {
		t.Fatalf("create second import: %v", err)
	}
	if first != "nuphy-air75-v2-via3" || second != "nuphy-air75-v2-via3-1" {
		t.Fatalf("unexpected folders %q %q", first, second)
	}
	p, err := LoadFile(filepath.Join(home, ".config", "keyghost", "profiles", first, "profile.json"))
	if err != nil {
		t.Fatalf("load imported profile: %v", err)
	}
	if p.Colors.Colors.Defaults.Bg != "#53575a" || p.Colors.Colors.Defaults.PressedBg != "" {
		t.Fatalf("expected neutral import colors, got %#v", p.Colors.Colors.Defaults)
	}
}

func TestValidateFileReportsWarnings(t *testing.T) {
	dir := t.TempDir()
	set := validDiskSet()
	code := 12
	set.Layout.Layout.Keys = append(set.Layout.Layout.Keys, Key{
		ID: "m0_1", Matrix: "0,1", X: 1, Y: 0, W: 1, H: 1, Enabled: true, Visible: true,
	})
	set.Layout.Matrix = Matrix{Rows: 1, Cols: 2}
	set.Binding.Entries["m0_1"] = Binding{
		Label:       "",
		Interactive: true,
		Input:       Input{Type: "system", Platform: "macos", Backend: "cg-event", KeyCode: &code},
	}
	set.Colors.KeyGroups["m0_1"] = "any"
	path := filepath.Join(dir, "profile.json")
	if err := SaveSplitNoBackup(path, set); err != nil {
		t.Fatalf("save split: %v", err)
	}
	report := ValidateFile(path)
	if !report.OK() {
		t.Fatalf("expected ok report, got %#v", report)
	}
	joined := strings.Join(report.Warnings, "\n")
	if !strings.Contains(joined, "duplicate keyCode") {
		t.Fatalf("expected validation warnings, got %#v", report.Warnings)
	}
	if strings.Contains(joined, "empty label") {
		t.Fatalf("empty label should be allowed, got %#v", report.Warnings)
	}
}

func TestValidateFileReportsBindingStateWarnings(t *testing.T) {
	dir := t.TempDir()
	set := validDiskSet()
	set.Layout.Layout.Keys = append(set.Layout.Layout.Keys,
		Key{ID: "visible_unbound", Matrix: "0,1", X: 1, Y: 0, W: 1, H: 1, Enabled: true, Visible: true},
		Key{ID: "hidden_interactive", Matrix: "0,2", X: 2, Y: 0, W: 1, H: 1, Enabled: true, Visible: false},
		Key{ID: "disabled_interactive", Matrix: "0,3", X: 3, Y: 0, W: 1, H: 1, Enabled: false, Visible: true},
	)
	set.Layout.Matrix = Matrix{Rows: 1, Cols: 4}
	code := 14
	set.Binding.Entries["visible_unbound"] = Binding{Label: "V", Interactive: false, Input: Input{Type: "none"}}
	set.Binding.Entries["hidden_interactive"] = Binding{Label: "H", Interactive: true, Input: Input{Type: "system", Platform: "macos", Backend: "cg-event", KeyCode: &code}}
	set.Binding.Entries["disabled_interactive"] = Binding{Label: "D", Interactive: true, Input: Input{Type: "system", Platform: "macos", Backend: "cg-event", KeyCode: &code}}
	set.Colors.KeyGroups["visible_unbound"] = "any"
	set.Colors.KeyGroups["hidden_interactive"] = "any"
	set.Colors.KeyGroups["disabled_interactive"] = "any"
	path := filepath.Join(dir, "profile.json")
	if err := SaveSplitNoBackup(path, set); err != nil {
		t.Fatalf("save split: %v", err)
	}
	report := ValidateFile(path)
	joined := strings.Join(report.Warnings, "\n")
	for _, want := range []string{"invisible but interactive", "disabled but interactive"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected warning %q, got %#v", want, report.Warnings)
		}
	}
	if strings.Contains(joined, "visible but not bound") {
		t.Fatalf("visible non-interactive keys should not warn, got %#v", report.Warnings)
	}
}

func TestStaticThemeResolvesDarkTheme(t *testing.T) {
	colors, ok := StaticTheme("dark")
	if !ok {
		t.Fatal("expected dark theme")
	}
	if colors.Defaults.Bg != "#1e1e2e" || colors.Defaults.PressedBg == "" {
		t.Fatalf("unexpected dark theme colors: %#v", colors.Defaults)
	}
	if _, ok := StaticTheme("missing"); ok {
		t.Fatal("missing theme should not resolve")
	}
}

func TestValidateFileAllowsEmptyVisibleLabel(t *testing.T) {
	dir := t.TempDir()
	set := validDiskSet()
	set.Binding.Entries["m0_0"] = Binding{
		Label:       "",
		Interactive: false,
		Input:       Input{Type: "none", Platform: "macos", Backend: "cg-event"},
	}
	path := filepath.Join(dir, "profile.json")
	if err := SaveSplitNoBackup(path, set); err != nil {
		t.Fatalf("save split: %v", err)
	}
	report := ValidateFile(path)
	if !report.OK() {
		t.Fatalf("expected ok report, got %#v", report)
	}
	for _, warning := range report.Warnings {
		if strings.Contains(warning, "empty label") {
			t.Fatalf("empty label should not warn, got %#v", report.Warnings)
		}
	}
}

func TestValidateFileWarnsForUnsupportedEffect(t *testing.T) {
	dir := t.TempDir()
	set := validDiskSet()
	set.Effects.Effects = Effects{
		Enabled: true,
		Active:  "missing",
		Presets: map[string]json.RawMessage{
			"missing": json.RawMessage(`{"type":"missing"}`),
		},
	}
	path := filepath.Join(dir, "profile.json")
	if err := SaveSplitNoBackup(path, set); err != nil {
		t.Fatalf("save split: %v", err)
	}
	report := ValidateFile(path)
	if !report.OK() {
		t.Fatalf("expected ok report, got %#v", report)
	}
	if !strings.Contains(strings.Join(report.Warnings, "\n"), `effect "missing" is configured but not supported`) {
		t.Fatalf("expected unsupported effect warning, got %#v", report.Warnings)
	}
}

func TestValidateFileReportsOverlappingVisibleKeys(t *testing.T) {
	dir := t.TempDir()
	set := validDiskSet()
	set.Layout.Layout.Keys = append(set.Layout.Layout.Keys, Key{
		ID: "m0_1", Matrix: "0,1", X: 0.5, Y: 0, W: 1, H: 1, Enabled: true, Visible: true,
	})
	set.Layout.Matrix = Matrix{Rows: 1, Cols: 2}
	set.Binding.Entries["m0_1"] = Binding{Label: "W", Input: Input{Type: "none"}}
	set.Colors.KeyGroups["m0_1"] = "any"
	path := filepath.Join(dir, "profile.json")
	if err := SaveSplitNoBackup(path, set); err != nil {
		t.Fatalf("save split: %v", err)
	}
	report := ValidateFile(path)
	if !report.OK() {
		t.Fatalf("expected ok report, got %#v", report)
	}
	if !strings.Contains(strings.Join(report.Warnings, "\n"), "overlap") {
		t.Fatalf("expected overlap warning, got %#v", report.Warnings)
	}
}

func TestValidateFileIgnoresOverlappingInvisibleKeys(t *testing.T) {
	dir := t.TempDir()
	set := validDiskSet()
	set.Layout.Layout.Keys = append(set.Layout.Layout.Keys, Key{
		ID: "m0_1", Matrix: "0,1", X: 0.5, Y: 0, W: 1, H: 1, Enabled: true, Visible: false,
	})
	set.Layout.Matrix = Matrix{Rows: 1, Cols: 2}
	set.Binding.Entries["m0_1"] = Binding{Label: "W", Input: Input{Type: "none"}}
	set.Colors.KeyGroups["m0_1"] = "any"
	path := filepath.Join(dir, "profile.json")
	if err := SaveSplitNoBackup(path, set); err != nil {
		t.Fatalf("save split: %v", err)
	}
	report := ValidateFile(path)
	if strings.Contains(strings.Join(report.Warnings, "\n"), "overlap") {
		t.Fatalf("did not expect overlap warning for invisible key, got %#v", report.Warnings)
	}
}

func TestValidateFileAllowsLayoutControls(t *testing.T) {
	dir := t.TempDir()
	set := validDiskSet()
	set.Layout.Layout.Controls = []Control{{
		ID: "encoder0", Type: "encoder", Label: "Vol", X: 2, Y: 0, W: 1, H: 1, Enabled: true, Visible: true,
	}}
	path := filepath.Join(dir, "profile.json")
	if err := SaveSplitNoBackup(path, set); err != nil {
		t.Fatalf("save split: %v", err)
	}
	report := ValidateFile(path)
	if !report.OK() {
		t.Fatalf("expected ok report, got %#v", report)
	}
}

func TestValidateFileRejectsInvalidLayoutControl(t *testing.T) {
	dir := t.TempDir()
	set := validDiskSet()
	set.Layout.Layout.Controls = []Control{{
		ID: "encoder0", X: 2, Y: 0, W: 1, H: 1, Enabled: true, Visible: true,
	}}
	path := filepath.Join(dir, "profile.json")
	if err := SaveSplitNoBackup(path, set); err != nil {
		t.Fatalf("save split: %v", err)
	}
	report := ValidateFile(path)
	if report.OK() {
		t.Fatalf("expected invalid control error, got %#v", report)
	}
	if !strings.Contains(strings.Join(report.Errors, "\n"), "type is required") {
		t.Fatalf("expected control type error, got %#v", report.Errors)
	}
}

func TestResolveColorsUsesKeyGroupAndPressedPriority(t *testing.T) {
	p := validLoadedProfile()
	key := p.Layout.Keys[0]

	normal := p.ResolveColors(key, false)
	if normal.Fg != "#ffffff" || normal.Border != "#f5c2e7" || normal.Bg != "#1e1e2e" {
		t.Fatalf("unexpected normal colors: %#v", normal)
	}
	pressed := p.ResolveColors(key, true)
	if pressed.Fg != "#11111b" || pressed.Bg != "#f5c2e7" || pressed.Border != "#f5c2e7" {
		t.Fatalf("unexpected pressed colors: %#v", pressed)
	}
}

func TestResolveColorsUsesReactiveEffectWhenEnabled(t *testing.T) {
	p := validLoadedProfile()
	effects, ok := EffectPreset("reactive")
	if !ok {
		t.Fatal("expected reactive effect preset")
	}
	p.Effects.Effects = effects

	pressed := p.ResolveColors(p.Layout.Keys[0], true)
	if pressed.Fg != "#111111" || pressed.Bg != "#f0c02d" || pressed.Border != "#d39a08" {
		t.Fatalf("expected reactive pressed colors, got %#v", pressed)
	}
}

func TestResolveColorsUsesAnimatedEffectsAtFrame(t *testing.T) {
	for _, name := range []string{"breathing", "wave", "rainbow"} {
		t.Run(name, func(t *testing.T) {
			p := validLoadedProfile()
			effects, ok := EffectPreset(name)
			if !ok {
				t.Fatalf("expected %s preset", name)
			}
			p.Effects.Effects = effects
			color := p.ResolveColorsAt(p.Layout.Keys[0], false, 250)
			if color.Bg == "" || color.Border == "" {
				t.Fatalf("expected animated color for %s, got %#v", name, color)
			}
		})
	}
}

func validDiskSet() DiskSet {
	p := validLoadedProfile()
	return DiskSet{
		Profile: profileShell(p),
		Layout:  LayoutFile{Version: 1, Matrix: p.Matrix, Layout: p.Layout},
		Binding: p.Bindings,
		Colors:  p.Colors,
		Effects: p.Effects,
	}
}

func validLoadedProfile() Profile {
	code := 12
	p := Profile{
		Version:   1,
		ProfileID: "test",
		Name:      "Test",
		Source:    Source{Type: "test"},
		Matrix:    Matrix{Rows: 1, Cols: 1},
		Layout: LayoutSpec{Unit: 4, CoordinateSystem: "kle-unit", Keys: []Key{{
			ID: "m0_0", Matrix: "0,0", X: 0, Y: 0, W: 1, H: 1, Enabled: true, Visible: true,
		}}},
		Bindings: BindingsFile{Version: 1, Entries: map[string]Binding{
			"m0_0": {Label: "Q", Interactive: true, Input: Input{Type: "system", Platform: "macos", Backend: "cg-event", KeyCode: &code}},
		}},
		Colors: ColorsFile{
			Version:   1,
			KeyGroups: map[string]string{"m0_0": "pinky"},
			Colors: Colors{
				Defaults: ColorSpec{Fg: "#cdd6f4", Bg: "#1e1e2e", Border: "#6c7086", PressedFg: "#11111b", PressedBg: "#f5c2e7", PressedBorder: "#f5c2e7"},
				Groups:   map[string]ColorSpec{"pinky": {Fg: "#f5c2e7", Border: "#f5c2e7"}},
				Keys:     map[string]ColorSpec{"m0_0": {Fg: "#ffffff"}},
			},
		},
		Effects: EffectsFile{Version: 1, Effects: DefaultEffects()},
	}
	p.applyDefaults()
	return p
}

func findKey(keys []Key, id string) *Key {
	for i := range keys {
		if keys[i].ID == id {
			return &keys[i]
		}
	}
	return nil
}

func assertPresetLabels(t *testing.T, set DiskSet, want map[string]string) {
	t.Helper()
	for id, expected := range want {
		binding, ok := set.Binding.Entries[id]
		if !ok {
			t.Fatalf("expected binding for %s", id)
		}
		if binding.Label != expected {
			t.Fatalf("expected %s label %q, got %q", id, expected, binding.Label)
		}
	}
	full := set.Profile
	full.Matrix = set.Layout.Matrix
	full.Layout = set.Layout.Layout
	full.Bindings = set.Binding
	full.Colors = set.Colors
	full.Effects = set.Effects
	full.applyDefaults()
	if err := full.Validate(); err != nil {
		t.Fatalf("expected preset to validate after label assertions: %v", err)
	}
}

func assertKeyHeightForLabel(t *testing.T, set DiskSet, label string, height float64) {
	t.Helper()
	for _, key := range set.Layout.Layout.Keys {
		binding := set.Binding.Entries[key.ID]
		if binding.Label == label {
			if key.H != height {
				t.Fatalf("expected %s height %v, got %v for %s", label, height, key.H, key.ID)
			}
			return
		}
	}
	t.Fatalf("expected label %q in preset", label)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
