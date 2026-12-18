package rancher

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestManager(t *testing.T) (*Manager, string) {
	t.Helper()
	dir := t.TempDir()
	tokens := NewFileTokenStore(filepath.Join(dir, "tokens.yaml"))
	metaPath := filepath.Join(dir, "servers.yaml")
	m, err := NewManager(tokens, metaPath)
	require.NoError(t, err)
	return m, metaPath
}

func TestManagerEmpty(t *testing.T) {
	m, _ := newTestManager(t)
	assert.Empty(t, m.List())
	_, ok := m.Get("nope")
	assert.False(t, ok)
}

func TestManagerConnectAddsConnection(t *testing.T) {
	m, metaPath := newTestManager(t)
	conn, err := m.Connect(context.Background(), ServerMeta{Name: "prod", URL: "https://r.example.com", Insecure: true}, "access:secret")
	require.NoError(t, err)
	require.NotNil(t, conn)
	assert.NotNil(t, conn.V1)
	assert.NotNil(t, conn.V3)

	got, ok := m.Get("prod")
	require.True(t, ok)
	assert.Equal(t, "https://r.example.com", got.Meta.URL)

	metas := m.List()
	require.Len(t, metas, 1)
	assert.Equal(t, "prod", metas[0].Name)

	// metadata persisted to disk; token NOT in the metadata file
	b, err := os.ReadFile(metaPath)
	require.NoError(t, err)
	assert.Contains(t, string(b), "r.example.com")
	assert.NotContains(t, string(b), "access:secret")
}

func TestManagerConnectPersistsTokenSeparately(t *testing.T) {
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "tokens.yaml")
	tokens := NewFileTokenStore(tokenPath)
	m, err := NewManager(tokens, filepath.Join(dir, "servers.yaml"))
	require.NoError(t, err)

	_, err = m.Connect(context.Background(), ServerMeta{Name: "prod", URL: "https://r"}, "tok-123")
	require.NoError(t, err)

	stored, err := tokens.Load("prod")
	require.NoError(t, err)
	assert.Equal(t, "tok-123", stored)
}

func TestManagerReloadRebuildsConnections(t *testing.T) {
	dir := t.TempDir()
	tokens := NewFileTokenStore(filepath.Join(dir, "tokens.yaml"))
	metaPath := filepath.Join(dir, "servers.yaml")

	m1, err := NewManager(tokens, metaPath)
	require.NoError(t, err)
	_, err = m1.Connect(context.Background(), ServerMeta{Name: "prod", URL: "https://r"}, "tok")
	require.NoError(t, err)

	// a fresh manager over the same files reconnects from persisted meta + token
	m2, err := NewManager(tokens, metaPath)
	require.NoError(t, err)
	conn, ok := m2.Get("prod")
	require.True(t, ok)
	assert.NotNil(t, conn.V1)
	assert.Len(t, m2.List(), 1)
}

func TestManagerMetaWithoutTokenIsListedButNotConnected(t *testing.T) {
	dir := t.TempDir()
	tokens := NewFileTokenStore(filepath.Join(dir, "tokens.yaml"))
	metaPath := filepath.Join(dir, "servers.yaml")

	m1, err := NewManager(tokens, metaPath)
	require.NoError(t, err)
	_, err = m1.Connect(context.Background(), ServerMeta{Name: "prod", URL: "https://r"}, "tok")
	require.NoError(t, err)

	// drop the token but keep the metadata, as if the keychain was cleared
	require.NoError(t, tokens.Delete("prod"))

	m2, err := NewManager(tokens, metaPath)
	require.NoError(t, err)
	assert.Len(t, m2.List(), 1, "server still known")
	_, ok := m2.Get("prod")
	assert.False(t, ok, "but not connected without a token")
}

func TestManagerDisconnect(t *testing.T) {
	m, _ := newTestManager(t)
	_, err := m.Connect(context.Background(), ServerMeta{Name: "prod", URL: "https://r"}, "tok")
	require.NoError(t, err)

	require.NoError(t, m.Disconnect("prod"))
	assert.Empty(t, m.List())
	_, ok := m.Get("prod")
	assert.False(t, ok)
}

func TestManagerMultipleServersInParallel(t *testing.T) {
	m, _ := newTestManager(t)
	_, err := m.Connect(context.Background(), ServerMeta{Name: "prod", URL: "https://prod"}, "t1")
	require.NoError(t, err)
	_, err = m.Connect(context.Background(), ServerMeta{Name: "dev", URL: "https://dev"}, "t2")
	require.NoError(t, err)

	assert.Len(t, m.List(), 2)
	_, ok1 := m.Get("prod")
	_, ok2 := m.Get("dev")
	assert.True(t, ok1)
	assert.True(t, ok2)
}

func TestManagerConnectRejectsBadCA(t *testing.T) {
	m, _ := newTestManager(t)
	_, err := m.Connect(context.Background(), ServerMeta{Name: "x", URL: "https://r", CACert: "not-a-cert"}, "tok")
	require.Error(t, err)
}
