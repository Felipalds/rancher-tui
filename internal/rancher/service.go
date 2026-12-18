package rancher

import (
	"context"
	"fmt"
	"sync"

	"github.com/Felipalds/rancher-tui/internal/apis/transport"
	v1 "github.com/Felipalds/rancher-tui/internal/apis/v1"
	"github.com/Felipalds/rancher-tui/internal/rancher/store"
)

// Service is the single entry point the TUI and CLI call. It hides the wiring
// between the connection Manager, the Steve/Norman API clients and the in-memory
// store: callers ask it to Watch a resource bucket and then read Snapshots that
// stay live, or perform writes — they never touch internal/apis directly.
type Service struct {
	mgr   *Manager
	store *store.Store

	mu      sync.Mutex
	watches map[store.Key]*v1.Watcher
}

// NewService builds a service over a connection manager and a store. mgr may be
// nil for store-only use (e.g. tests of Snapshot/Changes).
func NewService(mgr *Manager, st *store.Store) *Service {
	return &Service{mgr: mgr, store: st, watches: map[store.Key]*v1.Watcher{}}
}

// Snapshot returns the current live resources for a bucket.
func (s *Service) Snapshot(k store.Key) []v1.Resource { return s.store.Snapshot(k) }

// Changes signals which bucket changed, so the TUI can re-render without polling.
func (s *Service) Changes() <-chan store.Key { return s.store.Changes() }

// Watch makes a resource bucket live: it lists once to seed the store, then
// streams Steve watch events into it until StopWatch/StopAll or the connection
// drops. Calling Watch again for the same bucket is a no-op.
func (s *Service) Watch(ctx context.Context, server, cluster, resourceType string) error {
	key := store.Key{Server: server, Cluster: cluster, Type: resourceType}

	s.mu.Lock()
	if _, ok := s.watches[key]; ok {
		s.mu.Unlock()
		return nil // already watching
	}
	s.mu.Unlock()

	conn, ok := s.mgr.Get(server)
	if !ok {
		return fmt.Errorf("server %q is not connected", server)
	}

	// Seed the store with the current state so the view is populated immediately.
	col, err := conn.V1.List(ctx, cluster, resourceType, transport.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing %s on %s/%s: %w", resourceType, server, cluster, err)
	}
	s.store.Replace(key, col.Data)

	// Open the live stream and resume from the list's revision for a gap-free view.
	watcher, err := conn.V1.Watch(ctx, cluster)
	if err != nil {
		return fmt.Errorf("opening watch on %s/%s: %w", server, cluster, err)
	}
	if err := watcher.Subscribe(resourceType, col.Revision); err != nil {
		_ = watcher.Close()
		return fmt.Errorf("subscribing to %s: %w", resourceType, err)
	}

	s.mu.Lock()
	s.watches[key] = watcher
	s.mu.Unlock()

	go s.pump(key, watcher)
	return nil
}

// pump applies watch events to the store until the stream ends, then forgets it.
func (s *Service) pump(key store.Key, w *v1.Watcher) {
	for ev := range w.Events() {
		s.store.Apply(key, ev)
	}
	s.mu.Lock()
	if s.watches[key] == w {
		delete(s.watches, key)
	}
	s.mu.Unlock()
}

// StopWatch ends the live stream for one bucket (the seeded data stays in the
// store).
func (s *Service) StopWatch(k store.Key) {
	s.mu.Lock()
	w := s.watches[k]
	delete(s.watches, k)
	s.mu.Unlock()
	if w != nil {
		_ = w.Close()
	}
}

// StopAll ends every live stream (call on shutdown).
func (s *Service) StopAll() {
	s.mu.Lock()
	ws := make([]*v1.Watcher, 0, len(s.watches))
	for k, w := range s.watches {
		ws = append(ws, w)
		delete(s.watches, k)
	}
	s.mu.Unlock()
	for _, w := range ws {
		_ = w.Close()
	}
}

// activeWatchCount reports how many buckets are being watched (test helper).
func (s *Service) activeWatchCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.watches)
}
