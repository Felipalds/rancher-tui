package store

import (
	"testing"

	v1 "github.com/Felipalds/rancher-tui/internal/apis/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func res(id, ns, name string) v1.Resource {
	return v1.Resource{ID: id, Metadata: v1.Metadata{Namespace: ns, Name: name}}
}

func podKey() Key { return Key{Server: "prod", Cluster: "local", Type: v1.TypePod} }

func TestReplaceThenSnapshotSorted(t *testing.T) {
	s := New()
	k := podKey()
	s.Replace(k, []v1.Resource{
		res("ns2/b", "ns2", "b"),
		res("ns1/z", "ns1", "z"),
		res("ns1/a", "ns1", "a"),
	})

	snap := s.Snapshot(k)
	require.Len(t, snap, 3)
	// sorted by namespace then name
	assert.Equal(t, "ns1/a", snap[0].ID)
	assert.Equal(t, "ns1/z", snap[1].ID)
	assert.Equal(t, "ns2/b", snap[2].ID)
}

func TestApplyCreateChangeRemove(t *testing.T) {
	s := New()
	k := podKey()

	s.Apply(k, v1.Event{Type: v1.EventCreate, Resource: res("ns/p", "ns", "p")})
	assert.Len(t, s.Snapshot(k), 1)

	s.Apply(k, v1.Event{Type: v1.EventChange, Resource: v1.Resource{ID: "ns/p", Metadata: v1.Metadata{Namespace: "ns", Name: "p", ResourceVersion: "2"}}})
	snap := s.Snapshot(k)
	require.Len(t, snap, 1)
	assert.Equal(t, "2", snap[0].Metadata.ResourceVersion, "change should replace in place")

	s.Apply(k, v1.Event{Type: v1.EventRemove, Resource: res("ns/p", "ns", "p")})
	assert.Empty(t, s.Snapshot(k))
}

func TestKeysAreIsolated(t *testing.T) {
	s := New()
	local := Key{Server: "prod", Cluster: "local", Type: v1.TypePod}
	down := Key{Server: "prod", Cluster: "c-abc", Type: v1.TypePod}
	other := Key{Server: "dev", Cluster: "local", Type: v1.TypePod}

	s.Apply(local, v1.Event{Type: v1.EventCreate, Resource: res("ns/l", "ns", "l")})
	s.Apply(down, v1.Event{Type: v1.EventCreate, Resource: res("ns/d", "ns", "d")})

	assert.Len(t, s.Snapshot(local), 1)
	assert.Len(t, s.Snapshot(down), 1)
	assert.Empty(t, s.Snapshot(other))
	assert.Equal(t, "ns/l", s.Snapshot(local)[0].ID)
}

func TestChangesSignalsOnApply(t *testing.T) {
	s := New()
	k := podKey()
	s.Apply(k, v1.Event{Type: v1.EventCreate, Resource: res("ns/p", "ns", "p")})

	select {
	case got := <-s.Changes():
		assert.Equal(t, k, got)
	default:
		t.Fatal("expected a change signal")
	}
}

func TestChangesCoalesceWhenNotDrained(t *testing.T) {
	s := New()
	k := podKey()
	// Many applies without draining must not block (buffered + coalesced).
	for i := 0; i < 100; i++ {
		s.Apply(k, v1.Event{Type: v1.EventCreate, Resource: res("ns/p", "ns", "p")})
	}
	// At least one signal is available; the point is Apply never blocked.
	select {
	case <-s.Changes():
	default:
		t.Fatal("expected at least one buffered change signal")
	}
}

func TestSnapshotEmptyKey(t *testing.T) {
	s := New()
	assert.Empty(t, s.Snapshot(podKey()))
}
