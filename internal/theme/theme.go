package theme

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
)

type Theme struct {
	Name   string            `json:"name"`
	Colors map[string]string `json:"colors"`
	Style  Style             `json:"style"`
}

type Style struct {
	RoundedBorder bool `json:"roundedBorder"`
	ShowShadow    bool `json:"showShadow"`
	Compact       bool `json:"compact"`
}

var rgbColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func LoadFile(path string) (Theme, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Theme{}, err
	}

	var theme Theme
	if err := json.Unmarshal(data, &theme); err != nil {
		return Theme{}, err
	}
	if err := theme.Validate(); err != nil {
		return Theme{}, err
	}
	return theme, nil
}

func (t Theme) Validate() error {
	if t.Name == "" {
		return fmt.Errorf("theme name is required")
	}
	for name, value := range t.Colors {
		if value == "default" {
			continue
		}
		if len(value) <= 2 {
			var n int
			if _, err := fmt.Sscanf(value, "%d", &n); err == nil && n >= 0 && n <= 15 {
				continue
			}
		}
		if rgbColor.MatchString(value) {
			continue
		}
		return fmt.Errorf("theme color %q has unsupported value %q", name, value)
	}
	return nil
}
