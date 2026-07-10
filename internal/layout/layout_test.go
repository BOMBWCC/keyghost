package layout

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadLayoutValidatesRequiredFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layout.json")
	err := os.WriteFile(path, []byte(`{
		"name": "test",
		"description": "test layout",
		"unit": 4,
		"keys": [
			{"id":"a","label":"A","keyCode":0,"x":0,"y":0,"w":1,"h":1,"type":"normal"},
			{"id":"space","label":"Space","keyCode":49,"x":1,"y":0,"w":6.25,"h":1,"type":"space"}
		]
	}`), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadFile(path)
	if err != nil {
		t.Fatalf("load layout: %v", err)
	}
	if loaded.Name != "test" || len(loaded.Keys) != 2 {
		t.Fatalf("unexpected layout: %#v", loaded)
	}
}

func TestLoadLayoutRejectsDuplicateKeyCode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layout.json")
	err := os.WriteFile(path, []byte(`{
		"name": "bad",
		"unit": 4,
		"keys": [
			{"id":"a","label":"A","keyCode":0,"x":0,"y":0,"w":1,"h":1},
			{"id":"a2","label":"A2","keyCode":0,"x":1,"y":0,"w":1,"h":1}
		]
	}`), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := LoadFile(path); err == nil {
		t.Fatalf("expected duplicate keyCode validation error")
	}
}

func TestBundledLayoutsCoverV01RequiredKeys(t *testing.T) {
	required := map[int]string{
		0: "A", 11: "B", 8: "C",
		18: "1", 29: "0",
		27: "-", 24: "=", 33: "[", 30: "]", 42: "\\", 41: ";", 39: "'", 43: ",", 47: ".", 44: "/",
		49: "Space", 36: "Return", 53: "Esc", 48: "Tab", 51: "Delete",
		56: "Left Shift", 60: "Right Shift",
		59: "Left Control", 62: "Right Control",
		58: "Left Option", 61: "Right Option",
		55: "Left Command", 54: "Right Command",
	}
	for _, path := range []string{"../../layouts/ansi-80.json", "../../layouts/mac-ansi.json"} {
		loaded, err := LoadFile(path)
		if err != nil {
			t.Fatalf("load %s: %v", path, err)
		}
		keyCodes := map[int]bool{}
		for _, key := range loaded.Keys {
			keyCodes[key.KeyCode] = true
		}
		for keyCode, label := range required {
			if !keyCodes[keyCode] {
				t.Fatalf("%s missing required keyCode %d (%s)", path, keyCode, label)
			}
		}
	}
}

func TestNuphyAir75LayoutLoads(t *testing.T) {
	loaded, err := LoadFile("../../layouts/nuphy-air75-v2.json")
	if err != nil {
		t.Fatalf("load nuphy air75 layout: %v", err)
	}
	if loaded.Name != "NuPhy Air75 V2" {
		t.Fatalf("unexpected layout name %q", loaded.Name)
	}
	if len(loaded.Keys) < 75 {
		t.Fatalf("expected at least 75 keys, got %d", len(loaded.Keys))
	}
	var hasWideSpace, hasRightCommand bool
	for _, key := range loaded.Keys {
		if key.ID == "space" && key.W >= 6 {
			hasWideSpace = true
		}
		if key.ID == "cmd-2" && key.KeyCode == 54 {
			hasRightCommand = true
		}
	}
	if !hasWideSpace {
		t.Fatalf("expected wide space key")
	}
	if !hasRightCommand {
		t.Fatalf("expected right command key")
	}
}

func TestSaveWithBackupWritesLayoutAndBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layout.json")
	original := []byte(`{"name":"old","unit":4,"keys":[{"id":"a","label":"A","keyCode":0,"x":0,"y":0,"w":1,"h":1}]}`)
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}

	next := Layout{
		Name: "new", Unit: 4,
		Keys: []Keycap{{ID: "b", Label: "B", KeyCode: 11, X: 1, Y: 2, W: 1.5, H: 1, Type: "normal"}},
	}
	if err := SaveWithBackup(path, next); err != nil {
		t.Fatalf("save with backup: %v", err)
	}

	loaded, err := LoadFile(path)
	if err != nil {
		t.Fatalf("load saved layout: %v", err)
	}
	if loaded.Name != "new" || len(loaded.Keys) != 1 || loaded.Keys[0].ID != "b" {
		t.Fatalf("unexpected saved layout: %#v", loaded)
	}
	backup, err := os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if string(backup) != string(original) {
		t.Fatalf("backup mismatch: %s", string(backup))
	}
}
