package config

import (
	"encoding/json"
	"os"
)

type Config struct {
	Layout  string `json:"layout"`
	Theme   string `json:"theme"`
	Profile string `json:"profile"`
	Socket  string `json:"socket"`
	Source  string `json:"source"`
}

func Defaults() Config {
	return Config{
		Layout: "ansi-80",
		Theme:  "ghostty-ansi",
		Socket: "/tmp/keyghost.sock",
		Source: "socket",
	}
}

func Resolve(defaults, file, env, flags Config) Config {
	resolved := defaults
	overlay(&resolved, file)
	overlay(&resolved, env)
	overlay(&resolved, flags)
	return resolved
}

func LoadFile(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func overlay(base *Config, next Config) {
	if next.Layout != "" {
		base.Layout = next.Layout
	}
	if next.Theme != "" {
		base.Theme = next.Theme
	}
	if next.Profile != "" {
		base.Profile = next.Profile
	}
	if next.Socket != "" {
		base.Socket = next.Socket
	}
	if next.Source != "" {
		base.Source = next.Source
	}
}
