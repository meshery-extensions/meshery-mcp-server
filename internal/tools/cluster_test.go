package tools

import (
	"context"
	"testing"
)

func TestClusterTools_EmptyID(t *testing.T) {
	calls := map[string]func(*clusterHandler, string) error{
		"get_cluster": func(h *clusterHandler, id string) error {
			_, _, err := h.getCluster(context.Background(), nil, ClusterIDIn{ID: id})
			return err
		},
		"connect_cluster": func(h *clusterHandler, id string) error {
			_, _, err := h.connectCluster(context.Background(), nil, ClusterIDIn{ID: id})
			return err
		},
		"disconnect_cluster": func(h *clusterHandler, id string) error {
			_, _, err := h.disconnectCluster(context.Background(), nil, ClusterIDIn{ID: id})
			return err
		},
		"get_cluster_resources": func(h *clusterHandler, id string) error {
			_, _, err := h.getClusterResources(context.Background(), nil, ClusterIDIn{ID: id})
			return err
		},
		"get_cluster_nodes": func(h *clusterHandler, id string) error {
			_, _, err := h.getClusterNodes(context.Background(), nil, ClusterIDIn{ID: id})
			return err
		},
	}

	cases := []struct {
		name string
		id   string
	}{
		{name: "empty", id: ""},
		{name: "spaces", id: "   "},
		{name: "tabs and newline", id: " \t\n"},
	}

	for name, call := range calls {
		for _, tc := range cases {
			t.Run(name+"/"+tc.name, func(t *testing.T) {
				fake := &fakeRegistry{}
				h := &clusterHandler{registry: fake}

				err := call(h, tc.id)
				wantError(t, err, ErrRequiredArgumentCode, `"id"`)
				if fake.calls != 0 {
					t.Errorf("registry calls = %d, want 0", fake.calls)
				}
			})
		}
	}
}
