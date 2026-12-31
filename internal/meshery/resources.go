package meshery

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
)

const (
	meshSyncResourcesPath = "/api/system/meshsync/resources"
	runtimeHealthPath     = "/api/system/version"
	k8sContextsPath       = "/api/system/kubernetes/contexts"

	// k8sContextsPageSize is how many contexts are asked for at a time.
	// Meshery's contexts route takes only a numeric page size, not "all".
	k8sContextsPageSize = 100
	// meshSyncTopologyPageSize caps how many resources the topology returns,
	// so a large cluster does not flood the client. The reply's total_count
	// still gives the full count, so a cut-off topology is visible.
	meshSyncTopologyPageSize = 500
)

// errNoClusters is returned when Meshery knows no Kubernetes cluster to scope
// MeshSync resources to. An empty topology would read as an empty cluster.
var errNoClusters = errors.New("meshery has no Kubernetes cluster with a known server ID: " +
	"connect a cluster in Meshery so MeshSync can discover its resources")

type k8sContextsPage struct {
	TotalCount int `json:"totalCount"`
	Contexts   []struct {
		KubernetesServerID string `json:"kubernetesServerId"`
	} `json:"contexts"`
}

// MeshSyncTopology fetches MeshSync resources from Meshery Server for every
// Kubernetes cluster the user has a context for. Meshery returns no resources
// unless the request names the clusters.
func (r *Registry) MeshSyncTopology(ctx context.Context) (json.RawMessage, error) {
	ids, err := r.clusterIDs(ctx)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, errNoClusters
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	query := url.Values{
		"clusterIds": {string(encoded)},
		"pagesize":   {strconv.Itoa(meshSyncTopologyPageSize)},
	}
	var out json.RawMessage
	if err := r.Components.client.getJSON(ctx, meshSyncResourcesPath, query, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// clusterIDs returns the distinct Kubernetes server IDs of the user's
// contexts, which are the cluster IDs MeshSync stores resources under. A
// context whose cluster was never reached has no server ID and is skipped.
func (r *Registry) clusterIDs(ctx context.Context) ([]string, error) {
	seen := map[string]bool{}
	ids := []string{}
	for page, read := 0, 0; ; page++ {
		var out k8sContextsPage
		query := url.Values{
			"page":     {strconv.Itoa(page)},
			"pagesize": {strconv.Itoa(k8sContextsPageSize)},
		}
		if err := r.Components.client.getJSON(ctx, k8sContextsPath, query, &out); err != nil {
			return nil, err
		}
		for _, c := range out.Contexts {
			if c.KubernetesServerID != "" && !seen[c.KubernetesServerID] {
				seen[c.KubernetesServerID] = true
				ids = append(ids, c.KubernetesServerID)
			}
		}
		read += len(out.Contexts)
		if len(out.Contexts) == 0 || read >= out.TotalCount {
			return ids, nil
		}
	}
}

// RuntimeHealth fetches Meshery Server's runtime version/health status.
func (r *Registry) RuntimeHealth(ctx context.Context) (json.RawMessage, error) {
	var out json.RawMessage
	if err := r.Components.client.getJSON(ctx, runtimeHealthPath, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}
