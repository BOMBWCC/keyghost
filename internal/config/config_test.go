package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveAppliesFlagEnvFileDefaultPrecedence(t *testing.T) {
	defaults := Config{Layout: "ansi-80", Theme: "ghostty-ansi", Profile: "default-profile", Socket: "/tmp/keyghost.sock"}
	file := Config{Layout: "mac-ansi", Theme: "compact", Profile: "file-profile", Socket: "/tmp/file.sock"}
	env := Config{Layout: "env-layout", Profile: "env-profile"}
	flags := Config{Theme: "flag-theme", Profile: "flag-profile"}

	resolved := Resolve(defaults, file, env, flags)
	if resolved.Layout != "env-layout" {
		t.Fatalf("expected env layout, got %q", resolved.Layout)
	}
	if resolved.Theme != "flag-theme" {
		t.Fatalf("expected flag theme, got %q", resolved.Theme)
	}
	if resolved.Profile != "flag-profile" {
		t.Fatalf("expected flag profile, got %q", resolved.Profile)
	}
	if resolved.Socket != "/tmp/file.sock" {
		t.Fatalf("expected file socket, got %q", resolved.Socket)
	}
}

func TestLoadFileReadsJSONConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	err := os.WriteFile(path, []byte(`{
		"layout": "mac-ansi",
		"theme": "ghostty-ansi",
		"profile": "/tmp/profile.json",
		"socket": "/tmp/custom.sock",
		"source": "mock"
	}`), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Layout != "mac-ansi" || cfg.Theme != "ghostty-ansi" || cfg.Profile != "/tmp/profile.json" || cfg.Socket != "/tmp/custom.sock" || cfg.Source != "mock" {
		t.Fatalf("unexpected config: %#v", cfg)
	}
}
