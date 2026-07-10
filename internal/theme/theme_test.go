package theme

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadThemeSupportsANSIAndDefaultColors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "theme.json")
	err := os.WriteFile(path, []byte(`{
		"name":"ghostty-ansi",
		"colors":{
			"background":"default",
			"foreground":"default",
			"keyActiveBg":"4",
			"keyActiveFg":"0"
		},
		"style":{"compact":false}
	}`), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadFile(path)
	if err != nil {
		t.Fatalf("load theme: %v", err)
	}
	if loaded.Name != "ghostty-ansi" || loaded.Colors["keyActiveBg"] != "4" {
		t.Fatalf("unexpected theme: %#v", loaded)
	}
}
