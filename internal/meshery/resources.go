package meshery

import (
	"context"
	"encoding/json"
)

const (
	meshSyncResourcesPath = "/api/system/meshsync/resources"
	runtimeHealthPath     = "/api/system/version"
)

// MeshSyncTopology fetches MeshSync resources from Meshery Server.
func (r *Registry) MeshSyncTopology(ctx context.Context) (json.RawMessage, error) {
	var out json.RawMessage
	if err := r.Components.client.getJSON(ctx, meshSyncResourcesPath, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// RuntimeHealth fetches Meshery Server's runtime version/health status.
func (r *Registry) RuntimeHealth(ctx context.Context) (json.RawMessage, error) {
	var out json.RawMessage
	if err := r.Components.client.getJSON(ctx, runtimeHealthPath, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}
