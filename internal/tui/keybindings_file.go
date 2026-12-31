package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"

	"github.com/charmbracelet/bubbles/key"
)

// LoadKeyMap returns DefaultKeyMap merged with overrides from
// <home>/keybindings.json. Missing or malformed file returns defaults silently.
// Unknown field names are ignored so users can pin to old configs safely.
func LoadKeyMap(home string) KeyMap {
	km := DefaultKeyMap()
	if home == "" {
		return km
	}
	p := filepath.Join(home, "keybindings.json")
	b, err := os.ReadFile(p) //nolint:gosec // reads the configured path
	if err != nil {
		return km
	}
	var overrides map[string][]string
	if err := json.Unmarshal(b, &overrides); err != nil {
		return km
	}

	v := reflect.ValueOf(&km).Elem()
	for name, keys := range overrides {
		f := v.FieldByName(name)
		if !f.IsValid() || !f.CanSet() {
			continue
		}
		b, ok := reflect.TypeAssert[*key.Binding](f.Addr())
		if !ok {
			continue
		}
		// preserve existing help description if present
		*b = key.NewBinding(key.WithKeys(keys...), key.WithHelp(joinFirst(keys), b.Help().Desc))
	}
	return km
}

func joinFirst(keys []string) string {
	if len(keys) == 0 {
		return ""
	}
	return keys[0]
}
