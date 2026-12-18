package v1

// EventType is the kind of change Steve reports on a watch stream.
type EventType string

const (
	// EventCreate is a newly observed resource (also sent for every existing
	// resource when a watch first opens).
	EventCreate EventType = "resource.create"
	// EventChange is an update to an already-observed resource.
	EventChange EventType = "resource.change"
	// EventRemove is a deleted resource.
	EventRemove EventType = "resource.remove"
)

// Event is one decoded Steve watch message: the change type and the affected
// resource. The watch layer produces these; the store consumes them.
type Event struct {
	Type     EventType
	Resource Resource
}
