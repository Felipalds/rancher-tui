package preflight

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMissingTools(t *testing.T) {
	tests := []struct {
		name      string
		installed map[string]bool // binaries that resolve in PATH
		want      []string        // names expected missing, in order
	}{
		{
			name:      "all present",
			installed: map[string]bool{"tofu": true, "ansible-playbook": true},
			want:      nil,
		},
		{
			name:      "tofu missing",
			installed: map[string]bool{"ansible-playbook": true},
			want:      []string{"tofu"},
		},
		{
			name:      "ansible missing",
			installed: map[string]bool{"tofu": true},
			want:      []string{"ansible-playbook"},
		},
		{
			name:      "both missing",
			installed: map[string]bool{},
			want:      []string{"tofu", "ansible-playbook"},
		},
	}

	orig := lookPath
	defer func() { lookPath = orig }()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lookPath = func(name string) (string, error) {
				if tt.installed[name] {
					return "/usr/bin/" + name, nil
				}
				return "", errors.New("not found")
			}

			got := MissingTools()
			if tt.want == nil {
				assert.Empty(t, Names(got))
			} else {
				assert.Equal(t, tt.want, Names(got))
			}
		})
	}
}

func TestNames(t *testing.T) {
	assert.Equal(t,
		[]string{"tofu", "ansible-playbook"},
		Names([]Tool{{Name: "tofu"}, {Name: "ansible-playbook"}}),
	)
	assert.Empty(t, Names(nil))
}
