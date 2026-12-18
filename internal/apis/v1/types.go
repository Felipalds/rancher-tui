// Package v1 is the typed client for Rancher's Steve API (`/v1`): generic
// Kubernetes resources (pods, secrets, nodes, namespaces, deployments) and CRDs
// (Fleet, provisioning/management clusters) with uniform list/watch/sort/filter.
// It targets the Rancher-local cluster or any downstream cluster via the cluster
// proxy, and is built entirely on internal/apis/transport (no net/http here).
package v1

import "encoding/json"

// Steve resource type ids. Built-in Kubernetes kinds use short names; grouped and
// CRD kinds use dotted ids. See LEARN/steve-api.md.
const (
	TypePod                 = "pod"
	TypeSecret              = "secret"
	TypeConfigMap           = "configmap"
	TypeNamespace           = "namespace"
	TypeNode                = "node"
	TypeEvent               = "event"
	TypeDeployment          = "apps.deployment"
	TypeMgmtCluster         = "management.cattle.io.cluster"
	TypeProvisioningCluster = "provisioning.cattle.io.cluster"
	TypeCloudCredential     = "management.cattle.io.cloudcredential"
)

// State is the Steve-computed status Rancher adds to every resource's metadata
// (its colored dot in the dashboard): a name like "active"/"error" plus flags.
type State struct {
	Name          string `json:"name"`
	Error         bool   `json:"error"`
	Transitioning bool   `json:"transitioning"`
	Message       string `json:"message"`
}

// Metadata is the common subset of a Steve object's metadata the UI/store key on.
type Metadata struct {
	Name              string            `json:"name"`
	Namespace         string            `json:"namespace,omitempty"`
	UID               string            `json:"uid,omitempty"`
	ResourceVersion   string            `json:"resourceVersion,omitempty"`
	CreationTimestamp string            `json:"creationTimestamp,omitempty"`
	Labels            map[string]string `json:"labels,omitempty"`
	Annotations       map[string]string `json:"annotations,omitempty"`
	State             *State            `json:"state,omitempty"`
}

// Resource is one Steve object. The common envelope (id/type/metadata/links/
// actions) is typed for store keying and navigation; the full payload is kept in
// Raw so any kind can be decoded on demand with Into.
type Resource struct {
	ID       string            `json:"id"`
	Type     string            `json:"type"`
	Links    map[string]string `json:"links,omitempty"`
	Actions  map[string]string `json:"actions,omitempty"`
	Metadata Metadata          `json:"metadata"`
	Raw      json.RawMessage   `json:"-"`
}

// UnmarshalJSON keeps the full object bytes in Raw while decoding the common
// envelope fields.
func (r *Resource) UnmarshalJSON(b []byte) error {
	r.Raw = append(r.Raw[:0], b...)
	var shadow struct {
		ID       string            `json:"id"`
		Type     string            `json:"type"`
		Links    map[string]string `json:"links"`
		Actions  map[string]string `json:"actions"`
		Metadata Metadata          `json:"metadata"`
	}
	if err := json.Unmarshal(b, &shadow); err != nil {
		return err
	}
	r.ID, r.Type, r.Links, r.Actions, r.Metadata = shadow.ID, shadow.Type, shadow.Links, shadow.Actions, shadow.Metadata
	return nil
}

// Into decodes the full resource into a kind-specific struct.
func (r Resource) Into(v any) error { return json.Unmarshal(r.Raw, v) }

// Collection is a Steve list response.
type Collection struct {
	Type         string     `json:"type"`
	ResourceType string     `json:"resourceType"`
	Data         []Resource `json:"data"`
	Revision     string     `json:"revision"`
	Continue     string     `json:"continue"`
	Count        int        `json:"count"`
}
