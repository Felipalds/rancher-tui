package rancher

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/Felipalds/rancher-tui/internal/apis/transport"
	apiv1 "github.com/Felipalds/rancher-tui/internal/apis/v1"
	apiv3 "github.com/Felipalds/rancher-tui/internal/apis/v3"
	"gopkg.in/yaml.v3"
)

// ServerMeta is the non-secret description of a Rancher the user has connected to,
// persisted to disk. The token lives in the TokenStore, never here.
type ServerMeta struct {
	Name     string `yaml:"name"`
	URL      string `yaml:"url"`
	CACert   string `yaml:"caCert,omitempty"` // inline PEM or a path; empty uses system roots
	Insecure bool   `yaml:"insecure,omitempty"`
}

// Connection is one live connection to a Rancher: its metadata plus the Steve
// (v1) and Norman (v3) clients bound to it. The connection manager holds one per
// connected Rancher.
type Connection struct {
	Meta ServerMeta
	V1   *apiv1.Client
	V3   *apiv3.Client
	doer *transport.Doer
}

// Doer exposes the underlying transport (e.g. for the watch layer).
func (c *Connection) Doer() *transport.Doer { return c.doer }

// Manager keeps connections to multiple Ranchers open in parallel — there is no
// global "current server", so one slow or offline Rancher never blocks the
// others. It persists server metadata to a YAML file and tokens to a TokenStore.
type Manager struct {
	mu       sync.RWMutex
	metas    map[string]ServerMeta
	conns    map[string]*Connection
	tokens   TokenStore
	metaPath string
}

// NewManager loads persisted server metadata and rebuilds a connection for each
// server whose token is available; servers without a token are remembered (and
// listed) but left disconnected until the user logs in again.
func NewManager(tokens TokenStore, metaPath string) (*Manager, error) {
	m := &Manager{
		metas:    map[string]ServerMeta{},
		conns:    map[string]*Connection{},
		tokens:   tokens,
		metaPath: metaPath,
	}
	metas, err := m.loadMeta()
	if err != nil {
		return nil, err
	}
	for _, meta := range metas {
		m.metas[meta.Name] = meta
		tok, err := tokens.Load(meta.Name)
		if err != nil {
			continue // no token: known but not connected
		}
		conn, err := newConnection(meta, tok)
		if err != nil {
			continue // bad metadata (e.g. unreadable CA): keep it listed, not connected
		}
		m.conns[meta.Name] = conn
	}
	return m, nil
}

// Connect opens (or replaces) a connection to a Rancher, persisting its metadata
// and token. It does not perform a network round-trip; callers that want to
// verify reachability should follow with a lightweight API call.
func (m *Manager) Connect(ctx context.Context, meta ServerMeta, token string) (*Connection, error) {
	conn, err := newConnection(meta, token)
	if err != nil {
		return nil, err
	}
	if err := m.tokens.Save(meta.Name, token); err != nil {
		return nil, fmt.Errorf("saving token: %w", err)
	}

	m.mu.Lock()
	m.metas[meta.Name] = meta
	m.conns[meta.Name] = conn
	err = m.saveMetaLocked()
	m.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return conn, nil
}

// Get returns the live connection for a server, if connected.
func (m *Manager) Get(name string) (*Connection, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	c, ok := m.conns[name]
	return c, ok
}

// List returns all known servers (connected or not), sorted by name.
func (m *Manager) List() []ServerMeta {
	m.mu.RLock()
	out := make([]ServerMeta, 0, len(m.metas))
	for _, meta := range m.metas {
		out = append(out, meta)
	}
	m.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Disconnect forgets a server: closes/removes its connection, deletes its token
// and drops its metadata.
func (m *Manager) Disconnect(name string) error {
	m.mu.Lock()
	delete(m.conns, name)
	delete(m.metas, name)
	err := m.saveMetaLocked()
	m.mu.Unlock()
	if err != nil {
		return err
	}
	return m.tokens.Delete(name)
}

// newConnection builds the Steve/Norman clients for one server.
func newConnection(meta ServerMeta, token string) (*Connection, error) {
	doer, err := transport.NewDoer(meta.URL, token, meta.CACert, meta.Insecure)
	if err != nil {
		return nil, err
	}
	return &Connection{Meta: meta, V1: apiv1.New(doer), V3: apiv3.New(doer), doer: doer}, nil
}

// loadMeta reads the persisted server list; a missing file yields none.
func (m *Manager) loadMeta() ([]ServerMeta, error) {
	b, err := os.ReadFile(m.metaPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading servers %s: %w", m.metaPath, err)
	}
	var metas []ServerMeta
	if err := yaml.Unmarshal(b, &metas); err != nil {
		return nil, fmt.Errorf("decoding servers %s: %w", m.metaPath, err)
	}
	return metas, nil
}

// saveMetaLocked persists the server list (0600 file in a 0700 dir). Callers hold
// m.mu.
func (m *Manager) saveMetaLocked() error {
	metas := make([]ServerMeta, 0, len(m.metas))
	for _, meta := range m.metas {
		metas = append(metas, meta)
	}
	sort.Slice(metas, func(i, j int) bool { return metas[i].Name < metas[j].Name })

	if err := os.MkdirAll(filepath.Dir(m.metaPath), 0o700); err != nil {
		return err
	}
	b, err := yaml.Marshal(metas)
	if err != nil {
		return err
	}
	return os.WriteFile(m.metaPath, b, 0o600)
}
