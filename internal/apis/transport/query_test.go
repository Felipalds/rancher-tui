package transport

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestListOptionsValues(t *testing.T) {
	tests := []struct {
		name string
		opts ListOptions
		want map[string][]string
	}{
		{
			name: "empty is empty",
			opts: ListOptions{},
			want: map[string][]string{},
		},
		{
			name: "filters are repeated, not joined",
			opts: ListOptions{Filters: []string{"metadata.namespace=ns", "status.phase=Running"}},
			want: map[string][]string{"filter": {"metadata.namespace=ns", "status.phase=Running"}},
		},
		{
			name: "blank filters dropped",
			opts: ListOptions{Filters: []string{"", "a=b"}},
			want: map[string][]string{"filter": {"a=b"}},
		},
		{
			name: "sort limit continue revision watch",
			opts: ListOptions{Sort: "-metadata.name", Limit: 50, Continue: "tok", Revision: "123", Watch: true},
			want: map[string][]string{
				"sort":     {"-metadata.name"},
				"limit":    {"50"},
				"continue": {"tok"},
				"revision": {"123"},
				"watch":    {"true"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.opts.Values()
			assert.Equal(t, tt.want, map[string][]string(got))
		})
	}
}
