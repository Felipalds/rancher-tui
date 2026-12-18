package rancher

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Selection is the TUI's last-active scope: which Rancher, cluster and namespace
// were in focus. It is the only connection state rancher-tui persists; the
// server list and credentials belong to rancher-cli. No secrets are stored here.
type Selection struct {
	Server    string `yaml:"server"`
	Cluster   string `yaml:"cluster"`
	Namespace string `yaml:"namespace"`
}

// SelectionPath is where the selection is persisted (DataDir()/selection.yaml).
func SelectionPath() string { return filepath.Join(DataDir(), "selection.yaml") }

// LoadSelection reads the selection from path. A missing file is not an error;
// it yields the zero Selection.
func LoadSelection(path string) (Selection, error) {
	var s Selection
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return s, fmt.Errorf("reading selection %s: %w", path, err)
	}
	if err := yaml.Unmarshal(b, &s); err != nil {
		return s, fmt.Errorf("decoding selection %s: %w", path, err)
	}
	return s, nil
}

// Save writes the selection to path (mode 0600 in a 0700 directory).
func (s Selection) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := yaml.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}
