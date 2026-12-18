package v1

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Felipalds/rancher-tui/internal/apis/transport"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWatchReceivesEvents(t *testing.T) {
	upgrader := websocket.Upgrader{}
	var gotPath string
	var gotSub map[string]string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		// read the subscribe frame the client sends
		_ = conn.ReadJSON(&gotSub)
		// stream a create then a remove
		_ = conn.WriteJSON(map[string]any{
			"name": "resource.create", "resourceType": "pod",
			"data": map[string]any{"id": "ns/p1", "metadata": map[string]any{"name": "p1", "namespace": "ns"}},
		})
		_ = conn.WriteJSON(map[string]any{
			"name": "resource.remove", "resourceType": "pod",
			"data": map[string]any{"id": "ns/p1", "metadata": map[string]any{"name": "p1", "namespace": "ns"}},
		})
		// also send a non-resource event that must be ignored
		_ = conn.WriteJSON(map[string]any{"name": "resource.stop", "resourceType": "pod"})
		time.Sleep(50 * time.Millisecond)
	}))
	defer srv.Close()

	c := New(&transport.Doer{BaseURL: srv.URL, Token: "t", HTTP: srv.Client()})
	wr, err := c.Watch(context.Background(), "local")
	require.NoError(t, err)
	defer func() { _ = wr.Close() }()

	require.NoError(t, wr.Subscribe(TypePod, ""))

	ev1 := receive(t, wr)
	assert.Equal(t, EventCreate, ev1.Type)
	assert.Equal(t, "p1", ev1.Resource.Metadata.Name)

	ev2 := receive(t, wr)
	assert.Equal(t, EventRemove, ev2.Type)

	assert.Equal(t, "/v1/subscribe", gotPath)
	assert.Equal(t, "pod", gotSub["resourceType"])
}

func TestWatchDownstreamClusterProxyPath(t *testing.T) {
	upgrader := websocket.Upgrader{}
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		_ = conn.Close()
	}))
	defer srv.Close()

	c := New(&transport.Doer{BaseURL: srv.URL, HTTP: srv.Client()})
	wr, err := c.Watch(context.Background(), "c-m-abcde")
	require.NoError(t, err)
	_ = wr.Close()
	assert.Equal(t, "/k8s/clusters/c-m-abcde/v1/subscribe", gotPath)
}

func receive(t *testing.T, wr *Watcher) Event {
	t.Helper()
	select {
	case ev, ok := <-wr.Events():
		require.True(t, ok, "events channel closed early")
		return ev
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for a watch event")
		return Event{}
	}
}
