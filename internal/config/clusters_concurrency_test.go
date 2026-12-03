package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMutate_NoLostUpdates is the core regression test for issue #23. Many
// goroutines each run a read-modify-write that appends one entry. With the old
// unsynchronized Load→mutate→Save, concurrent writers that loaded the same stale
// snapshot would overwrite each other and lose updates. Routed through Mutate,
// every update must survive. Run with -race to also catch map data races.
func TestMutate_NoLostUpdates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")

	require.NoError(t, Mutate(path, func(c *ClustersConfig) {
		c.AddCluster("c", &ClusterConfig{Status: "running"})
	}))

	const n = 50
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			err := Mutate(path, func(c *ClustersConfig) {
				cl, ok := c.GetCluster("c")
				if !ok {
					return
				}
				cl.InstanceIPs = append(cl.InstanceIPs, fmt.Sprintf("10.0.0.%d", i))
				c.AddCluster("c", cl)
			})
			assert.NoError(t, err)
		}(i)
	}
	wg.Wait()

	got, err := LoadClustersConfig(path)
	require.NoError(t, err)
	cl, ok := got.GetCluster("c")
	require.True(t, ok)
	assert.Len(t, cl.InstanceIPs, n, "every concurrent read-modify-write must be preserved (no lost updates)")
}

// TestMutate_DeletedClusterIsNotResurrected reproduces the exact symptom from
// issue #23: a delete interleaved with status writes. The status writers mirror
// updateClusterStatus — they only act if the cluster still exists. Because each
// transaction reads a fresh, locked snapshot, a writer can never resurrect a
// cluster the delete already removed.
func TestMutate_DeletedClusterIsNotResurrected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")

	require.NoError(t, Mutate(path, func(c *ClustersConfig) {
		c.AddCluster("victim", &ClusterConfig{Status: "deleting"})
		c.AddCluster("keep", &ClusterConfig{Status: "running"})
	}))

	const n = 30
	var wg sync.WaitGroup

	// Status writers racing against the delete.
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = Mutate(path, func(c *ClustersConfig) {
				if cl, ok := c.GetCluster("victim"); ok {
					cl.Status = "creating"
					c.AddCluster("victim", cl)
				}
			})
		}()
	}

	// The delete.
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = Mutate(path, func(c *ClustersConfig) {
			c.DeleteCluster("victim")
		})
	}()

	wg.Wait()

	got, err := LoadClustersConfig(path)
	require.NoError(t, err)
	_, ok := got.GetCluster("victim")
	assert.False(t, ok, "deleted cluster must not reappear after concurrent status writes")
	_, ok = got.GetCluster("keep")
	assert.True(t, ok, "unrelated clusters must be preserved")
}

// TestSave_AtomicPermsAndNoTempLeftover verifies the atomic Save: it keeps the
// 0600 secret permission and leaves no temp file behind after the rename.
func TestSave_AtomicPermsAndNoTempLeftover(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	cfg := &ClustersConfig{Clusters: map[string]*ClusterConfig{
		"a": {Status: "running"},
	}}
	require.NoError(t, cfg.Save(path))

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0600), info.Mode().Perm(), "config holds secrets and must stay 0600")

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, e := range entries {
		assert.Falsef(t, strings.HasPrefix(e.Name(), ".config-"), "temp file left behind: %s", e.Name())
	}
	assert.Len(t, entries, 1, "only the config file should remain")

	// The written file round-trips.
	got, err := LoadClustersConfig(path)
	require.NoError(t, err)
	_, ok := got.GetCluster("a")
	assert.True(t, ok)
}

// TestSave_AtomicOverwriteKeepsPreviousOnMarshalOnly is a light check that a
// second Save overwrites cleanly (rename over an existing file) without error or
// leftover temp files.
func TestSave_AtomicOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	require.NoError(t, (&ClustersConfig{Clusters: map[string]*ClusterConfig{"a": {Status: "running"}}}).Save(path))
	require.NoError(t, (&ClustersConfig{Clusters: map[string]*ClusterConfig{"b": {Status: "failed"}}}).Save(path))

	got, err := LoadClustersConfig(path)
	require.NoError(t, err)
	_, hasA := got.GetCluster("a")
	_, hasB := got.GetCluster("b")
	assert.False(t, hasA, "overwrite should replace the whole file")
	assert.True(t, hasB)

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 1, "no temp file should remain after overwrite")
}

// TestMutate_CreatesFileWhenMissing confirms the first transaction against a
// nonexistent path creates the file (LoadClustersConfig tolerates a missing file).
func TestMutate_CreatesFileWhenMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.yaml")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))

	err := Mutate(path, func(c *ClustersConfig) {
		c.AddCluster("fresh", &ClusterConfig{Status: "creating"})
	})
	require.NoError(t, err)

	got, err := LoadClustersConfig(path)
	require.NoError(t, err)
	_, ok := got.GetCluster("fresh")
	assert.True(t, ok)
}
