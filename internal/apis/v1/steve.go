package v1

import (
	"context"

	"github.com/Felipalds/rancher-tui/internal/apis/transport"
)

// Client is a Steve (`/v1`) client for one Rancher server. It is stateless beyond
// its Doer, so the connection manager keeps one per connected Rancher.
type Client struct {
	doer *transport.Doer
}

// New returns a Steve client over the given transport.
func New(d *transport.Doer) *Client { return &Client{doer: d} }

// List returns all resources of a type in a cluster (local or downstream),
// honoring the server-side filter/sort/pagination in opts.
func (c *Client) List(ctx context.Context, clusterID, resourceType string, opts transport.ListOptions) (*Collection, error) {
	var col Collection
	if err := c.doer.Get(ctx, resourcePath(clusterID, resourceType), opts.Values(), &col); err != nil {
		return nil, err
	}
	return &col, nil
}

// Get reads one resource. For namespaced kinds pass namespace and name; for
// cluster-scoped kinds leave namespace empty and pass name.
func (c *Client) Get(ctx context.Context, clusterID, resourceType, namespace, name string) (*Resource, error) {
	var res Resource
	if err := c.doer.Get(ctx, resourcePath(clusterID, resourceType, namespace, name), nil, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Create POSTs a new resource of the type to its collection. obj is any value
// that marshals to the resource's JSON (e.g. a map or a kind-specific struct).
func (c *Client) Create(ctx context.Context, clusterID, resourceType string, obj any) (*Resource, error) {
	var res Resource
	if err := c.doer.Post(ctx, resourcePath(clusterID, resourceType), obj, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Update PUTs a full replacement of a resource. As with Get, namespace is empty
// for cluster-scoped kinds.
func (c *Client) Update(ctx context.Context, clusterID, resourceType, namespace, name string, obj any) (*Resource, error) {
	var res Resource
	if err := c.doer.Put(ctx, resourcePath(clusterID, resourceType, namespace, name), obj, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Delete removes a resource. namespace is empty for cluster-scoped kinds.
func (c *Client) Delete(ctx context.Context, clusterID, resourceType, namespace, name string) error {
	return c.doer.Delete(ctx, resourcePath(clusterID, resourceType, namespace, name), nil)
}
