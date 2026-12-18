package rancher

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	v1 "github.com/Felipalds/rancher-tui/internal/apis/v1"
	"github.com/Felipalds/rancher-tui/internal/rancher/store"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeSteveServer serves a Steve list endpoint plus the /v1/subscribe websocket.
func fakeSteveServer(t *testing.T) *httptest.Server {
	t.Helper()
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/pod":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"type": "collection", "resourceType": "pod", "revision": "10",
				"data": []map[string]any{
					{"id": "ns/p0", "type": "pod", "metadata": map[string]any{"name": "p0", "namespace": "ns"}},
				},
			})
		case "/v1/subscribe":
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()
			var sub map[string]string
			_ = conn.ReadJSON(&sub)
			_ = conn.WriteJSON(map[string]any{
				"name": "resource.create", "resourceType": "pod",
				"data": map[string]any{"id": "ns/p1", "type": "pod", "metadata": map[string]any{"name": "p1", "namespace": "ns"}},
			})
			time.Sleep(200 * time.Millisecond)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestServiceWatchPopulatesStoreFromListThenEvents(t *testing.T) {
	srv := fakeSteveServer(t)
	mgr, _ := newTestManager(t)
	_, err := mgr.Connect(context.Background(), ServerMeta{Name: "prod", URL: srv.URL}, "tok")
	require.NoError(t, err)

	st := store.New()
	svc := NewService(mgr, st)
	defer svc.StopAll()

	key := store.Key{Server: "prod", Cluster: "local", Type: v1.TypePod}
	require.NoError(t, svc.Watch(context.Background(), "prod", "local", v1.TypePod))

	// p0 from the initial list, p1 from the watch stream
	require.Eventually(t, func() bool {
		return len(st.Snapshot(key)) == 2
	}, 2*time.Second, 10*time.Millisecond, "store should hold list + streamed pods")

	names := []string{}
	for _, r := range st.Snapshot(key) {
		names = append(names, r.Metadata.Name)
	}
	assert.Equal(t, []string{"p0", "p1"}, names)
}

func TestServiceWatchUnknownServerErrors(t *testing.T) {
	mgr, _ := newTestManager(t)
	svc := NewService(mgr, store.New())
	err := svc.Watch(context.Background(), "ghost", "local", v1.TypePod)
	require.Error(t, err)
}

func TestServiceWatchIsIdempotent(t *testing.T) {
	srv := fakeSteveServer(t)
	mgr, _ := newTestManager(t)
	_, err := mgr.Connect(context.Background(), ServerMeta{Name: "prod", URL: srv.URL}, "tok")
	require.NoError(t, err)

	svc := NewService(mgr, store.New())
	defer svc.StopAll()

	require.NoError(t, svc.Watch(context.Background(), "prod", "local", v1.TypePod))
	// a second Watch for the same bucket is a no-op, not an error
	require.NoError(t, svc.Watch(context.Background(), "prod", "local", v1.TypePod))
	assert.Equal(t, 1, svc.activeWatchCount())
}

func TestServiceSnapshotAndChangesDelegate(t *testing.T) {
	st := store.New()
	svc := NewService(nil, st)
	key := store.Key{Server: "s", Cluster: "local", Type: v1.TypePod}
	st.Apply(key, v1.Event{Type: v1.EventCreate, Resource: v1.Resource{ID: "ns/p", Metadata: v1.Metadata{Name: "p", Namespace: "ns"}}})

	assert.Len(t, svc.Snapshot(key), 1)
	select {
	case got := <-svc.Changes():
		assert.Equal(t, key, got)
	default:
		t.Fatal("expected change signal via service")
	}
}
