package meshery

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// fakeMeshery serves the two Meshery routes the topology resource reads,
// with Meshery Server's semantics:
//   - /api/system/kubernetes/contexts pages the user's contexts with a
//     zero-based page and a numeric pagesize; the local provider rejects
//     anything else, "all" included, with HTTP 400.
//   - /api/system/meshsync/resources keeps only the resources whose cluster
//     is in the JSON array in clusterIds. Without clusterIds Meshery filters
//     on an empty list, which matches nothing.
type fakeMeshery struct {
	contexts  []map[string]any
	resources []map[string]string
	requests  []string
}

func (f *fakeMeshery) serve(t *testing.T) *Registry {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/system/kubernetes/contexts", func(w http.ResponseWriter, r *http.Request) {
		f.requests = append(f.requests, r.URL.RequestURI())
		q := r.URL.Query()
		page, err := strconv.Atoi(q.Get("page"))
		if err != nil {
			page = 0
		}
		size, err := strconv.Atoi(q.Get("pagesize"))
		if err != nil || size <= 0 {
			http.Error(w, "invalid page size", http.StatusBadRequest)
			return
		}
		out := []map[string]any{}
		for i := page * size; i < len(f.contexts) && i < (page+1)*size; i++ {
			out = append(out, f.contexts[i])
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"page": page, "pageSize": size, "totalCount": len(f.contexts), "contexts": out,
		})
	})
	mux.HandleFunc("/api/system/meshsync/resources", func(w http.ResponseWriter, r *http.Request) {
		f.requests = append(f.requests, r.URL.RequestURI())
		ids := []string{}
		if raw := r.URL.Query().Get("clusterIds"); raw != "" {
			if err := json.Unmarshal([]byte(raw), &ids); err != nil {
				http.Error(w, "clusterIds is not a JSON array", http.StatusBadRequest)
				return
			}
		}
		want := map[string]bool{}
		for _, id := range ids {
			want[id] = true
		}
		out := []map[string]string{}
		for _, res := range f.resources {
			if want[res["cluster_id"]] {
				out = append(out, res)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"page": 0, "total_count": len(out), "resources": out})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return NewRegistry(NewClient(srv.URL))
}

type topologyPage struct {
	TotalCount int               `json:"total_count"`
	Resources  []json.RawMessage `json:"resources"`
}

func readTopology(t *testing.T, r *Registry) topologyPage {
	t.Helper()
	raw, err := r.MeshSyncTopology(context.Background())
	if err != nil {
		t.Fatalf("MeshSyncTopology: %v", err)
	}
	var page topologyPage
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return page
}

func TestMeshSyncTopology_ReturnsDiscoveredResources(t *testing.T) {
	f := &fakeMeshery{
		contexts: []map[string]any{{"id": "ctx-1", "name": "kind", "kubernetesServerId": "cluster-a"}},
		resources: []map[string]string{
			{"id": "r1", "kind": "Pod", "cluster_id": "cluster-a"},
			{"id": "r2", "kind": "Service", "cluster_id": "cluster-a"},
		},
	}
	page := readTopology(t, f.serve(t))
	if page.TotalCount != 2 || len(page.Resources) != 2 {
		t.Fatalf("topology has %d resources (total_count %d), want 2", len(page.Resources), page.TotalCount)
	}
}

func TestMeshSyncTopology_Request(t *testing.T) {
	f := &fakeMeshery{contexts: []map[string]any{
		{"id": "ctx-1", "kubernetesServerId": "cluster-a"},
		{"id": "ctx-2", "kubernetesServerId": "cluster-b"},
		{"id": "ctx-3", "kubernetesServerId": "cluster-a"}, // a second context for the same cluster
		{"id": "ctx-4"}, // not reachable yet, so no server ID
	}}
	readTopology(t, f.serve(t))

	last := f.requests[len(f.requests)-1]
	if !strings.HasPrefix(last, "/api/system/meshsync/resources?") {
		t.Fatalf("last request = %s, want the MeshSync resources route with a query", last)
	}
	u, err := url.Parse(last)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if got, want := q.Get("clusterIds"), `["cluster-a","cluster-b"]`; got != want {
		t.Errorf("clusterIds = %s, want %s", got, want)
	}
	if got, want := q.Get("pagesize"), strconv.Itoa(meshSyncTopologyPageSize); got != want {
		t.Errorf("pagesize = %s, want %s", got, want)
	}
}

func TestMeshSyncTopology_ReadsEveryContextPage(t *testing.T) {
	f := &fakeMeshery{}
	for i := range k8sContextsPageSize + 1 {
		f.contexts = append(f.contexts, map[string]any{"id": fmt.Sprint("ctx-", i), "kubernetesServerId": fmt.Sprint("cluster-", i)})
	}
	f.resources = []map[string]string{{"id": "r1", "kind": "Pod", "cluster_id": fmt.Sprint("cluster-", k8sContextsPageSize)}}

	page := readTopology(t, f.serve(t))
	if page.TotalCount != 1 {
		t.Fatalf("total_count = %d, want 1: the cluster on the second page of contexts was left out (requests %q)", page.TotalCount, f.requests)
	}
}

func TestMeshSyncTopology_NoClusters(t *testing.T) {
	for name, contexts := range map[string][]map[string]any{
		"no contexts":         nil,
		"no server IDs known": {{"id": "ctx-1", "name": "kind"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeMeshery{contexts: contexts}
			_, err := f.serve(t).MeshSyncTopology(context.Background())
			if err == nil || !strings.Contains(err.Error(), "no Kubernetes cluster") {
				t.Fatalf("err = %v, want one saying Meshery knows no Kubernetes cluster", err)
			}
			for _, req := range f.requests {
				if strings.HasPrefix(req, "/api/system/meshsync/resources") {
					t.Errorf("asked for MeshSync resources with no cluster to scope them: %s", req)
				}
			}
		})
	}
}

func TestMeshSyncTopology_ContextsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	if _, err := NewRegistry(NewClient(srv.URL)).MeshSyncTopology(context.Background()); err == nil {
		t.Fatal("MeshSyncTopology returned no error when Meshery could not list contexts")
	}
}
