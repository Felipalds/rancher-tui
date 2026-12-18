package transport

import (
	"net/url"
	"strconv"
)

// ListOptions carries Steve's server-side collection controls so that filtering,
// sorting and pagination happen on the Rancher server rather than client-side.
// The zero value lists everything. Values renders it to query parameters.
type ListOptions struct {
	Filters  []string // each "field=value" (or "field~value" for substring); Steve ANDs them
	Sort     string   // field name; prefix with "-" for descending
	Limit    int      // page size; 0 means server default
	Continue string   // opaque page token returned by a previous list
	Revision string   // resourceVersion to resume a watch from
	Watch    bool     // open a watch stream instead of a one-shot list
}

// Values renders the options as URL query parameters. Multiple filters are
// repeated (?filter=a&filter=b), which is how Steve expects them; blank filters
// are dropped.
func (o ListOptions) Values() url.Values {
	v := url.Values{}
	for _, f := range o.Filters {
		if f != "" {
			v.Add("filter", f)
		}
	}
	if o.Sort != "" {
		v.Set("sort", o.Sort)
	}
	if o.Limit > 0 {
		v.Set("limit", strconv.Itoa(o.Limit))
	}
	if o.Continue != "" {
		v.Set("continue", o.Continue)
	}
	if o.Revision != "" {
		v.Set("revision", o.Revision)
	}
	if o.Watch {
		v.Set("watch", "true")
	}
	return v
}
