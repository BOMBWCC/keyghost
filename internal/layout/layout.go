package layout

import (
	"encoding/json"
	"fmt"
	"os"
)

type Layout struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Unit        float64  `json:"unit"`
	Keys        []Keycap `json:"keys"`
}

type Keycap struct {
	ID      string  `json:"id"`
	Label   string  `json:"label"`
	KeyCode int     `json:"keyCode"`
	Matrix  string  `json:"matrix,omitempty"`
	Group   string  `json:"group,omitempty"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	W       float64 `json:"w"`
	H       float64 `json:"h"`
	Type    string  `json:"type,omitempty"`
}

func LoadFile(path string) (Layout, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Layout{}, err
	}

	var layout Layout
	if err := json.Unmarshal(data, &layout); err != nil {
		return Layout{}, err
	}
	if err := layout.Validate(); err != nil {
		return Layout{}, err
	}
	return layout, nil
}

func SaveFile(path string, layout Layout) error {
	if err := layout.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(layout, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func SaveWithBackup(path string, layout Layout) error {
	if existing, err := os.ReadFile(path); err == nil {
		if err := os.WriteFile(path+".bak", existing, 0o644); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return SaveFile(path, layout)
}

func (l Layout) Validate() error {
	if l.Name == "" {
		return fmt.Errorf("layout name is required")
	}
	if l.Unit <= 0 {
		return fmt.Errorf("layout unit must be positive")
	}
	if len(l.Keys) == 0 {
		return fmt.Errorf("layout keys are required")
	}

	seenIDs := map[string]bool{}
	seenKeyCodes := map[int]string{}
	for _, key := range l.Keys {
		if key.ID == "" {
			return fmt.Errorf("key id is required")
		}
		if seenIDs[key.ID] {
			return fmt.Errorf("duplicate key id %q", key.ID)
		}
		seenIDs[key.ID] = true
		if key.Label == "" {
			return fmt.Errorf("key %q label is required", key.ID)
		}
		if key.W <= 0 || key.H <= 0 {
			return fmt.Errorf("key %q width and height must be positive", key.ID)
		}
		if existing, ok := seenKeyCodes[key.KeyCode]; ok {
			return fmt.Errorf("duplicate keyCode %d for %q and %q", key.KeyCode, existing, key.ID)
		}
		seenKeyCodes[key.KeyCode] = key.ID
	}
	return nil
}
