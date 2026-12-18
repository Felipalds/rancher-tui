package views

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHasTerraformState(t *testing.T) {
	// Minimal valid state with one managed resource.
	stateWithResource := `{"version":4,"resources":[{"type":"aws_instance","name":"k8s_node"}]}`
	// Fresh state after init with nothing applied.
	emptyState := `{"version":4,"resources":[]}`

	tests := []struct {
		name  string
		setup func(dir string)
		want  bool
	}{
		{
			name:  "no state file (create aborted before apply)",
			setup: func(dir string) {},
			want:  false,
		},
		{
			name: "empty state (apply created nothing)",
			setup: func(dir string) {
				require.NoError(t, os.WriteFile(filepath.Join(dir, "terraform.tfstate"), []byte(emptyState), 0600))
			},
			want: false,
		},
		{
			name: "state with a managed resource",
			setup: func(dir string) {
				require.NoError(t, os.WriteFile(filepath.Join(dir, "terraform.tfstate"), []byte(stateWithResource), 0600))
			},
			want: true,
		},
		{
			name: "unparseable state is treated as present (destroy anyway)",
			setup: func(dir string) {
				require.NoError(t, os.WriteFile(filepath.Join(dir, "terraform.tfstate"), []byte("{not json"), 0600))
			},
			want: true,
		},
		{
			name: "only a truncated main.tf, no state (the teste0 case)",
			setup: func(dir string) {
				// Unclosed provider block, exactly how an aborted render leaves it.
				require.NoError(t, os.WriteFile(filepath.Join(dir, "main.tf"), []byte("provider \"aws\" {\n  region = \"us-east-2\""), 0600))
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.setup(dir)
			assert.Equal(t, tt.want, hasTerraformState(dir))
		})
	}
}

func TestHasTerraformState_MissingBuildDir(t *testing.T) {
	// A directory that doesn't exist has no state.
	assert.False(t, hasTerraformState(filepath.Join(t.TempDir(), "does-not-exist")))
}
