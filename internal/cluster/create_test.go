package cluster

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeSpec(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cluster.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestLoadClusterSpec(t *testing.T) {
	t.Run("valid spec", func(t *testing.T) {
		path := writeSpec(t, `
name: demo
provider:
  type: aws
  config:
    region: us-east-1
    subnet_id: subnet-123
    security_group_id: sg-123
    access_key: AKIA
    secret_key: secret
kubernetes:
  distribution: rke2
  config:
    rke2_version: v1.33.7+rke2r1
ssh:
  key_name: my-key
  private_key_path: /home/me/.ssh/id_rsa
  user: ubuntu
cluster:
  node_prefix: demo-node
  instance_count: 1
`)
		name, cc, err := loadClusterSpec(path)
		require.NoError(t, err)
		assert.Equal(t, "demo", name)
		assert.Equal(t, "aws", cc.Provider.Type)
		assert.Equal(t, "rke2", cc.Kubernetes.Distribution)
		assert.Equal(t, "us-east-1", cc.Provider.Config["region"])
		assert.Equal(t, 1, cc.Cluster.InstanceCount)
	})

	t.Run("missing name is rejected", func(t *testing.T) {
		path := writeSpec(t, `
provider:
  type: aws
kubernetes:
  distribution: rke2
`)
		_, _, err := loadClusterSpec(path)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "'name' is required")
	})

	t.Run("blank name is rejected", func(t *testing.T) {
		path := writeSpec(t, "name: \"   \"\n")
		_, _, err := loadClusterSpec(path)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "'name' is required")
	})

	t.Run("invalid yaml is rejected", func(t *testing.T) {
		path := writeSpec(t, "name: demo\n\tbad: : :\n")
		_, _, err := loadClusterSpec(path)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to parse")
	})

	t.Run("missing file is rejected", func(t *testing.T) {
		_, _, err := loadClusterSpec(filepath.Join(t.TempDir(), "nope.yaml"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to read")
	})
}
