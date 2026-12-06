package tools

import (
	"context"
	"testing"
)

func TestClusterTools_EmptyID(t *testing.T) {
	calls := map[string]func(*clusterHandler) error{
		"get_cluster": func(h *clusterHandler) error {
			_, _, err := h.getCluster(context.Background(), nil, ClusterIDIn{})
			return err
		},
		"connect_cluster": func(h *clusterHandler) error {
			_, _, err := h.connectCluster(context.Background(), nil, ClusterIDIn{})
			return err
		},
		"disconnect_cluster": func(h *clusterHandler) error {
			_, _, err := h.disconnectCluster(context.Background(), nil, ClusterIDIn{})
			return err
		},
		"get_cluster_resources": func(h *clusterHandler) error {
			_, _, err := h.getClusterResources(context.Background(), nil, ClusterIDIn{})
			return err
		},
		"get_cluster_nodes": func(h *clusterHandler) error {
			_, _, err := h.getClusterNodes(context.Background(), nil, ClusterIDIn{})
			return err
		},
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			fake := &fakeRegistry{}
			h := &clusterHandler{registry: fake}

			err := call(h)
			wantError(t, err, ErrRequiredArgumentCode, `"id"`)
			if fake.calls != 0 {
				t.Errorf("registry calls = %d, want 0", fake.calls)
			}
		})
	}
}
