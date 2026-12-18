// Package store is rancher-tui's in-memory cache of live Rancher resources. It is
// partitioned by (server, cluster, type) and fed by Steve watch events; a change
// signal lets the TUI re-render without polling. Nothing here is persisted to
// disk, and secret values live only in the fetched objects held here — never
// written out (see #41). Pure logic, safe for concurrent use.
package store

import (
	"sort"
	"sync"

	v1 "github.com/Felipalds/rancher-tui/internal/apis/v1"
)

// Key identifies one bucket of resources: a type within a cluster within a
// connected Rancher server.
type Key struct {
	Server  string
	Cluster string
	Type    string
}

// Store holds resources partitioned by Key and signals which buckets change.
type Store struct {
	mu      sync.RWMutex
	data    map[Key]map[string]v1.Resource
	changes chan Key
}

// New returns an empty store. Changes() is buffered so writers never block.
func New() *Store {
	return &Store{
		data:    make(map[Key]map[string]v1.Resource),
		changes: make(chan Key, 1),
	}
}

// Changes emits the Key of a bucket whenever it changes. It is buffered to depth
// one and coalescing: bursts collapse into a single pending signal, so a slow
// reader never blocks a watch goroutine. Treat it as a "something changed, re-read
// via Snapshot" nudge, not an event log.
func (s *Store) Changes() <-chan Key { return s.changes }

// Replace sets the full contents of a bucket (used for the initial list / resync).
func (s *Store) Replace(k Key, list []v1.Resource) {
	s.mu.Lock()
	m := make(map[string]v1.Resource, len(list))
	for _, r := range list {
		m[r.ID] = r
	}
	s.data[k] = m
	s.mu.Unlock()
	s.notify(k)
}

// Apply mutates a bucket from a single watch event.
func (s *Store) Apply(k Key, ev v1.Event) {
	s.mu.Lock()
	m := s.data[k]
	if m == nil {
		m = make(map[string]v1.Resource)
		s.data[k] = m
	}
	switch ev.Type {
	case v1.EventRemove:
		delete(m, ev.Resource.ID)
	default: // create or change: upsert
		m[ev.Resource.ID] = ev.Resource
	}
	s.mu.Unlock()
	s.notify(k)
}

// Snapshot returns the bucket's resources sorted by namespace then name — a copy,
// safe to hand to the UI.
func (s *Store) Snapshot(k Key) []v1.Resource {
	s.mu.RLock()
	m := s.data[k]
	out := make([]v1.Resource, 0, len(m))
	for _, r := range m {
		out = append(out, r)
	}
	s.mu.RUnlock()

	sort.Slice(out, func(i, j int) bool {
		if out[i].Metadata.Namespace != out[j].Metadata.Namespace {
			return out[i].Metadata.Namespace < out[j].Metadata.Namespace
		}
		return out[i].Metadata.Name < out[j].Metadata.Name
	})
	return out
}

// notify sends a non-blocking, coalescing change signal for k.
func (s *Store) notify(k Key) {
	select {
	case s.changes <- k:
	default: // a signal is already pending; coalesce
	}
}
