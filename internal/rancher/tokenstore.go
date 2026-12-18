package rancher

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"gopkg.in/yaml.v3"
)

// ErrTokenNotFound is returned by TokenStore.Load when no token is stored for a
// server.
var ErrTokenNotFound = errors.New("token not found")

// TokenStore persists per-Rancher API tokens (access:secret). It is an interface
// so the OS keychain can be plugged in later; FileTokenStore is the headless
// fallback. Tokens are the only credential rancher-tui stores; resource secret
// values are never written to disk.
type TokenStore interface {
	Save(server, token string) error
	Load(server string) (string, error)
	Delete(server string) error
}

// FileTokenStore keeps tokens in a single 0600 YAML file (map of server -> token)
// inside a 0700 directory. It is the fallback used where an OS keychain is not
// available (headless / no D-Bus; see LEARN/os-keychains-and-secret-service.md).
type FileTokenStore struct {
	path string
	mu   sync.Mutex
}

// NewFileTokenStore returns a token store backed by the YAML file at path.
func NewFileTokenStore(path string) *FileTokenStore { return &FileTokenStore{path: path} }

// Save stores (or overwrites) the token for server.
func (s *FileTokenStore) Save(server, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.read()
	if err != nil {
		return err
	}
	m[server] = token
	return s.write(m)
}

// Load returns the token for server, or ErrTokenNotFound.
func (s *FileTokenStore) Load(server string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.read()
	if err != nil {
		return "", err
	}
	tok, ok := m[server]
	if !ok {
		return "", ErrTokenNotFound
	}
	return tok, nil
}

// Delete removes the token for server; a missing entry is not an error.
func (s *FileTokenStore) Delete(server string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.read()
	if err != nil {
		return err
	}
	if _, ok := m[server]; !ok {
		return nil
	}
	delete(m, server)
	return s.write(m)
}

// read loads the token map; a missing file yields an empty map.
func (s *FileTokenStore) read() (map[string]string, error) {
	b, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}, nil
		}
		return nil, fmt.Errorf("reading token store %s: %w", s.path, err)
	}
	m := map[string]string{}
	if err := yaml.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("decoding token store %s: %w", s.path, err)
	}
	if m == nil {
		m = map[string]string{}
	}
	return m, nil
}

// write persists the token map (0600 file in a 0700 dir).
func (s *FileTokenStore) write(m map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	b, err := yaml.Marshal(m)
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, b, 0o600)
}
