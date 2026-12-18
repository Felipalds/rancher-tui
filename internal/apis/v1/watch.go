package v1

import (
	"context"

	"github.com/gorilla/websocket"
)

// eventBuffer bounds the per-watch event channel; a slow consumer applies
// backpressure to the read loop rather than growing memory unbounded.
const eventBuffer = 256

// Watcher is a live subscription to one cluster's Steve `/v1/subscribe` websocket.
// A single Watcher multiplexes many resource types: call Subscribe once per type,
// then drain Events until Close (or the connection drops, which closes Events).
type Watcher struct {
	conn   *websocket.Conn
	events chan Event
}

// subscribeMsg is the frame sent to Steve to begin watching a resource type.
// ResourceVersion, when set, resumes from a known revision (gap-free reconnect).
type subscribeMsg struct {
	ResourceType    string `json:"resourceType"`
	ResourceVersion string `json:"resourceVersion,omitempty"`
}

// wsMessage is one inbound Steve event; Name carries the EventType and Data the
// affected resource.
type wsMessage struct {
	Name         string   `json:"name"`
	ResourceType string   `json:"resourceType"`
	Data         Resource `json:"data"`
}

// Watch opens the subscribe websocket for a cluster (local or downstream) and
// starts reading events in the background.
func (c *Client) Watch(ctx context.Context, clusterID string) (*Watcher, error) {
	conn, err := c.doer.Dial(ctx, resourcePath(clusterID, "subscribe"), nil)
	if err != nil {
		return nil, err
	}
	w := &Watcher{conn: conn, events: make(chan Event, eventBuffer)}
	go w.readLoop()
	return w, nil
}

// Subscribe asks Steve to stream events for a resource type on this connection.
// Pass revision to resume from a known point, or "" to start fresh (Steve replays
// the current state as resource.create events).
func (w *Watcher) Subscribe(resourceType, revision string) error {
	return w.conn.WriteJSON(subscribeMsg{ResourceType: resourceType, ResourceVersion: revision})
}

// Events is the stream of decoded resource events. It is closed when the watch
// ends (Close, context cancel, or a connection error).
func (w *Watcher) Events() <-chan Event { return w.events }

// Close ends the subscription and the read loop.
func (w *Watcher) Close() error { return w.conn.Close() }

// readLoop decodes inbound frames into typed Events until the connection closes.
func (w *Watcher) readLoop() {
	defer close(w.events)
	for {
		var msg wsMessage
		if err := w.conn.ReadJSON(&msg); err != nil {
			return
		}
		t := EventType(msg.Name)
		switch t {
		case EventCreate, EventChange, EventRemove:
			w.events <- Event{Type: t, Resource: msg.Data}
		default:
			// Non-resource frames (resource.stop, resource.error, counts, …) are
			// control/aggregate messages we don't surface to the store.
		}
	}
}
