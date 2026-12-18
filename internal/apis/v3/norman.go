// Package v3 is the typed client for Rancher's Norman management API (`/v3`):
// Rancher-specific objects (clusters, cloud-credentials, projects, tokens,
// settings) rather than raw Kubernetes. Where v1 (Steve) is generic Kubernetes,
// v3 is how we create and manage the Rancher itself. Built on
// internal/apis/transport (no net/http here).
package v3

import (
	"context"
	"encoding/json"
	"net/url"

	"github.com/Felipalds/rancher-tui/internal/apis/transport"
)

// Norman resource type ids (schema ids, camelCase).
const (
	TypeCluster         = "cluster"
	TypeProject         = "project"
	TypeToken           = "token"
	TypeCloudCredential = "cloudCredential"
	TypeSetting         = "setting"
	TypeUser            = "user"
)

// Resource is one Norman object. Norman puts name/description/labels at the root
// (not under metadata); we keep the common envelope typed and the full payload in
// Raw for kind-specific decoding via Into.
type Resource struct {
	ID      string            `json:"id"`
	Type    string            `json:"type"`
	Name    string            `json:"name,omitempty"`
	Links   map[string]string `json:"links,omitempty"`
	Actions map[string]string `json:"actions,omitempty"`
	Raw     json.RawMessage   `json:"-"`
}

// UnmarshalJSON keeps the full object in Raw while decoding the common envelope.
func (r *Resource) UnmarshalJSON(b []byte) error {
	r.Raw = append(r.Raw[:0], b...)
	var shadow struct {
		ID      string            `json:"id"`
		Type    string            `json:"type"`
		Name    string            `json:"name"`
		Links   map[string]string `json:"links"`
		Actions map[string]string `json:"actions"`
	}
	if err := json.Unmarshal(b, &shadow); err != nil {
		return err
	}
	r.ID, r.Type, r.Name, r.Links, r.Actions = shadow.ID, shadow.Type, shadow.Name, shadow.Links, shadow.Actions
	return nil
}

// Into decodes the full resource into a kind-specific struct.
func (r Resource) Into(v any) error { return json.Unmarshal(r.Raw, v) }

// Collection is a Norman list response.
type Collection struct {
	Type string     `json:"type"`
	Data []Resource `json:"data"`
}

// Client is a Norman (`/v3`) client for one Rancher server.
type Client struct {
	doer *transport.Doer
}

// New returns a Norman client over the given transport.
func New(d *transport.Doer) *Client { return &Client{doer: d} }

// List returns all objects of a management type.
func (c *Client) List(ctx context.Context, resourceType string, opts transport.ListOptions) (*Collection, error) {
	var col Collection
	if err := c.doer.Get(ctx, "/v3/"+resourceType, opts.Values(), &col); err != nil {
		return nil, err
	}
	return &col, nil
}

// Get reads one management object by id.
func (c *Client) Get(ctx context.Context, resourceType, id string) (*Resource, error) {
	var res Resource
	if err := c.doer.Get(ctx, "/v3/"+resourceType+"/"+id, nil, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Create POSTs a new management object to its collection.
func (c *Client) Create(ctx context.Context, resourceType string, obj any) (*Resource, error) {
	var res Resource
	if err := c.doer.Post(ctx, "/v3/"+resourceType, obj, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Action invokes a Norman resource action (POST /v3/<type>/<id>?action=<action>),
// e.g. a cluster's generateKubeconfig. body may be nil.
func (c *Client) Action(ctx context.Context, resourceType, id, action string, body any) (*Resource, error) {
	var res Resource
	path := "/v3/" + resourceType + "/" + id + "?" + url.Values{"action": {action}}.Encode()
	if err := c.doer.Post(ctx, path, body, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Delete removes a management object by id.
func (c *Client) Delete(ctx context.Context, resourceType, id string) error {
	return c.doer.Delete(ctx, "/v3/"+resourceType+"/"+id, nil)
}
