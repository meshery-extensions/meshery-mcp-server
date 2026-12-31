package tools

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"slices"
	"strings"
	"testing"

	"github.com/gofrs/uuid"
	"github.com/meshery/meshkit/errors"
	relationshipv1alpha3 "github.com/meshery/schemas/models/v1alpha3/relationship"
	modelv1beta1 "github.com/meshery/schemas/models/v1beta1/model"
	componentv1beta3 "github.com/meshery/schemas/models/v1beta3/component"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// fakeRegistry implements Registry. Each method records that it was called
// and what it received, and returns the configured values.
type fakeRegistry struct {
	components    []componentv1beta3.ComponentDefinition
	component     componentv1beta3.ComponentDefinition
	designs       []DesignSummary
	models        []modelv1beta1.ModelDefinition
	model         modelv1beta1.ModelDefinition
	relationships []relationshipv1alpha3.RelationshipDefinition
	err           error

	calls        int
	gotPage      int
	gotPageSize  int
	gotQuery     string
	gotKind      string
	gotModel     string
	gotID        string
	gotRelFilter RelationshipFilter
}

func (f *fakeRegistry) SearchComponents(_ context.Context, query, kind, model string, page, pageSize int) ([]componentv1beta3.ComponentDefinition, error) {
	f.calls++
	f.gotQuery, f.gotKind, f.gotModel, f.gotPage, f.gotPageSize = query, kind, model, page, pageSize
	return f.components, f.err
}

func (f *fakeRegistry) GetComponent(_ context.Context, id string) (componentv1beta3.ComponentDefinition, error) {
	f.calls++
	f.gotID = id
	return f.component, f.err
}

func (f *fakeRegistry) ListDesigns(_ context.Context, search string, page, pageSize int) ([]DesignSummary, error) {
	f.calls++
	f.gotQuery, f.gotPage, f.gotPageSize = search, page, pageSize
	return f.designs, f.err
}

func (f *fakeRegistry) ListConnections(_ context.Context, search string, page, pageSize int) ([]ConnectionSummary, error) {
	f.calls++
	f.gotQuery, f.gotPage, f.gotPageSize = search, page, pageSize
	return nil, f.err
}

var _ ClusterRegistry = (*fakeRegistry)(nil)

func (f *fakeRegistry) GetCluster(_ context.Context, id string) (ClusterSummary, error) {
	f.calls++
	f.gotID = id
	return ClusterSummary{}, f.err
}

func (f *fakeRegistry) ConnectCluster(_ context.Context, id string) (ClusterSummary, error) {
	f.calls++
	f.gotID = id
	return ClusterSummary{}, f.err
}

func (f *fakeRegistry) DisconnectCluster(_ context.Context, id string) error {
	f.calls++
	f.gotID = id
	return f.err
}

func (f *fakeRegistry) GetClusterResources(_ context.Context, id string) ([]string, error) {
	f.calls++
	f.gotID = id
	return nil, f.err
}

func (f *fakeRegistry) GetClusterNodes(_ context.Context, id string) ([]string, error) {
	f.calls++
	f.gotID = id
	return nil, f.err
}

func (f *fakeRegistry) ListEnvironments(_ context.Context, search string, page, pageSize int) ([]EnvironmentSummary, error) {
	f.calls++
	f.gotQuery, f.gotPage, f.gotPageSize = search, page, pageSize
	return nil, f.err
}

func (f *fakeRegistry) ListModels(_ context.Context, _ string, page, pageSize int) ([]modelv1beta1.ModelDefinition, error) {
	f.calls++
	f.gotPage, f.gotPageSize = page, pageSize
	return f.models, f.err
}

func (f *fakeRegistry) GetModel(_ context.Context, id string) (modelv1beta1.ModelDefinition, error) {
	f.calls++
	f.gotID = id
	return f.model, f.err
}

func (f *fakeRegistry) ListRelationships(_ context.Context, filter RelationshipFilter, page, pageSize int) ([]relationshipv1alpha3.RelationshipDefinition, error) {
	f.calls++
	f.gotRelFilter, f.gotPage, f.gotPageSize = filter, page, pageSize
	return f.relationships, f.err
}

// mustUUID parses a UUID literal for test fixtures.
func mustUUID(t *testing.T, s string) uuid.UUID {
	t.Helper()
	id, err := uuid.FromString(s)
	if err != nil {
		t.Fatalf("parsing UUID %q: %v", s, err)
	}
	return id
}

// wantError checks that err is the MeshKit error with code and that its text
// contains each of texts, for example the cause it wraps.
func wantError(t *testing.T, err error, code string, texts ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("want error %s, got nil", code)
	}
	if got := errors.GetCode(err); got != code {
		t.Errorf("error code = %q, want %q (error: %v)", got, code, err)
	}
	for _, text := range texts {
		if !strings.Contains(err.Error(), text) {
			t.Errorf("error %q does not contain %q", err.Error(), text)
		}
	}
}

func newServer() *mcp.Server {
	return mcp.NewServer(&mcp.Implementation{Name: "test", Version: "v0.0.0"}, nil)
}

// protocolVersions are the two protocol eras clients use: the current
// sessionless protocol and the last one with an initialize handshake, which
// most hosts still speak.
var protocolVersions = []string{"2026-07-28", "2025-11-25"}

// connect registers the tools on a server and returns a client session
// connected to it over in-memory transports, speaking protocolVersion.
func connect(t *testing.T, r Registry, protocolVersion string) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()

	s := newServer()
	if _, err := Register(s, r); err != nil {
		t.Fatalf("Register: %v", err)
	}

	st, ct := mcp.NewInMemoryTransports()
	ss, err := s.Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = ss.Close() })

	c := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "v0.0.0"}, nil)
	cs, err := c.Connect(ctx, ct, &mcp.ClientSessionOptions{ProtocolVersion: protocolVersion})
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func TestRegister_RequiresDependencies(t *testing.T) {
	tests := []struct {
		name     string
		server   *mcp.Server
		registry Registry
		wantErr  string
	}{
		{name: "nil server", server: nil, registry: &fakeRegistry{}, wantErr: "MCP server is required to register tools"},
		{name: "nil registry", server: newServer(), registry: nil, wantErr: "Meshery registry is required to register tools"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Register(tt.server, tt.registry)
			if err == nil || errors.GetSDescription(err) != tt.wantErr {
				t.Fatalf("want error %q, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestRegister_ReturnsToolNames(t *testing.T) {
	names, err := Register(newServer(), &fakeRegistry{})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	want := []string{"search_components", "get_component", "validate_component_config", "list_connections", "list_designs", "list_environments", "list_models", "get_model", "list_relationships", "get_cluster", "connect_cluster", "disconnect_cluster", "get_cluster_resources", "get_cluster_nodes"}
	if !slices.Equal(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}
}

func TestTools_List(t *testing.T) {
	wantRequired := map[string][]string{
		"search_components":         nil,
		"get_component":             {"id"},
		"validate_component_config": {"configuration", "id"},
		"get_cluster":               {"id"},
		"connect_cluster":           {"id"},
		"disconnect_cluster":        {"id"},
		"get_cluster_resources":     {"id"},
		"get_cluster_nodes":         {"id"},
		"list_connections":          nil,
		"list_designs":              nil,
		"list_environments":         nil,
		"list_models":               nil,
		"get_model":                 {"id"},
		"list_relationships":        nil,
	}
	// Expected annotations per tool. Every tool is read-only except the
	// cluster connection tools, which change connection state:
	// connect_cluster is additive and idempotent, disconnect_cluster is
	// idempotent with DestructiveHint left at its default (true, i.e. nil).
	type wantAnnotations struct {
		readOnly    bool
		idempotent  bool
		destructive *bool
	}
	wantAnnotation := map[string]wantAnnotations{
		"search_components":         {readOnly: true},
		"get_component":             {readOnly: true},
		"validate_component_config": {readOnly: true},
		"get_cluster":               {readOnly: true},
		"connect_cluster":           {idempotent: true, destructive: new(bool)},
		"disconnect_cluster":        {idempotent: true},
		"get_cluster_resources":     {readOnly: true},
		"get_cluster_nodes":         {readOnly: true},
		"list_connections":          {readOnly: true},
		"list_designs":              {readOnly: true},
		"list_environments":         {readOnly: true},
		"list_models":               {readOnly: true},
		"get_model":                 {readOnly: true},
		"list_relationships":        {readOnly: true},
	}
	implemented := []string{"list_models", "get_model", "list_relationships", "search_components", "get_component", "validate_component_config"}
	var want []string
	for name := range wantRequired {
		want = append(want, name)
	}
	slices.Sort(want)

	for _, version := range protocolVersions {
		t.Run(version, func(t *testing.T) {
			cs := connect(t, &fakeRegistry{}, version)

			res, err := cs.ListTools(context.Background(), nil)
			if err != nil {
				t.Fatalf("ListTools: %v", err)
			}

			var got []string
			for _, tool := range res.Tools {
				got = append(got, tool.Name)

				wantAnn, ok := wantAnnotation[tool.Name]
				if !ok {
					t.Errorf("%s: no expected annotations recorded", tool.Name)
				} else if tool.Annotations == nil {
					t.Errorf("%s: want annotations %+v, got nil", tool.Name, wantAnn)
				} else {
					got := tool.Annotations
					if got.ReadOnlyHint != wantAnn.readOnly {
						t.Errorf("%s: ReadOnlyHint = %t, want %t", tool.Name, got.ReadOnlyHint, wantAnn.readOnly)
					}
					if got.IdempotentHint != wantAnn.idempotent {
						t.Errorf("%s: IdempotentHint = %t, want %t", tool.Name, got.IdempotentHint, wantAnn.idempotent)
					}
					if (got.DestructiveHint == nil) != (wantAnn.destructive == nil) ||
						(got.DestructiveHint != nil && wantAnn.destructive != nil && *got.DestructiveHint != *wantAnn.destructive) {
						t.Errorf("%s: DestructiveHint = %v, want %v", tool.Name, got.DestructiveHint, wantAnn.destructive)
					}
				}
				placeholder := strings.Contains(tool.Description, notImplementedNote)
				if placeholder == slices.Contains(implemented, tool.Name) {
					t.Errorf("%s: description says not implemented = %t", tool.Name, placeholder)
				}

				required := requiredFields(t, tool.InputSchema)
				if !slices.Equal(required, wantRequired[tool.Name]) {
					t.Errorf("%s: required = %v, want %v", tool.Name, required, wantRequired[tool.Name])
				}
			}

			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("tools = %v, want %v", got, want)
			}
		})
	}
}

func requiredFields(t *testing.T, schema any) []string {
	t.Helper()
	b, err := json.Marshal(schema)
	if err != nil {
		t.Fatalf("marshal schema: %v", err)
	}
	var s struct {
		Required []string `json:"required"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatalf("unmarshal schema: %v", err)
	}
	slices.Sort(s.Required)
	return s.Required
}

func TestTools_Call(t *testing.T) {
	tests := []struct {
		name        string
		tool        string
		args        map[string]any
		wantIsError bool
		wantCalls   int
	}{
		{name: "missing required argument is a tool error", tool: "get_component",
			args: map[string]any{}, wantIsError: true, wantCalls: 0},
		{name: "optional arguments may be omitted", tool: "search_components",
			args: map[string]any{"query": "deployment"}, wantCalls: 1},
		{name: "no arguments needed", tool: "list_models",
			args: map[string]any{}, wantCalls: 1},
		{name: "empty id is rejected by the handler", tool: "get_model",
			args: map[string]any{"id": ""}, wantIsError: true, wantCalls: 0},
	}
	for _, version := range protocolVersions {
		for _, tt := range tests {
			t.Run(version+"/"+tt.name, func(t *testing.T) {
				fake := &fakeRegistry{}
				cs := connect(t, fake, version)

				res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tt.tool, Arguments: tt.args})
				if err != nil {
					t.Fatalf("CallTool returned a protocol error: %v", err)
				}
				if res.IsError != tt.wantIsError {
					t.Errorf("IsError = %v, want %v (content: %v)", res.IsError, tt.wantIsError, res.Content)
				}
				if fake.calls != tt.wantCalls {
					t.Errorf("registry calls = %d, want %d", fake.calls, tt.wantCalls)
				}
			})
		}
	}
}

func TestFromRegistry(t *testing.T) {
	wrap := func(err error) error { return ErrListModels(err) }

	t.Run("MeshKit error passes through unchanged", func(t *testing.T) {
		original := errors.New("test-code", errors.Alert,
			[]string{"Short"}, []string{"Long"}, []string{"Cause"}, []string{"Remedy"})
		if got := fromRegistry(original, wrap); got != original {
			t.Errorf("fromRegistry = %v, want the original error", got)
		}
	})

	t.Run("other errors are wrapped", func(t *testing.T) {
		got := fromRegistry(stderrors.New("connection refused"), wrap)
		wantError(t, got, ErrListModelsCode, "connection refused")
	})
}

func TestTools_RegistryErrorIsToolError(t *testing.T) {
	errUnavailable := stderrors.New("unavailable")

	for _, version := range protocolVersions {
		t.Run(version, func(t *testing.T) {
			cs := connect(t, &fakeRegistry{err: errUnavailable}, version)

			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
				Name:      "get_component",
				Arguments: map[string]any{"id": "c1"},
			})
			if err != nil {
				t.Fatalf("CallTool returned a protocol error: %v", err)
			}
			if !res.IsError || len(res.Content) == 0 {
				t.Fatalf("want a tool error the model can read, got %+v", res)
			}
			text, _ := res.Content[0].(*mcp.TextContent)
			if text == nil || !strings.Contains(text.Text, `Getting component "c1" failed`) || !strings.Contains(text.Text, "unavailable") {
				t.Errorf("error text = %v, want the operation and the cause", res.Content)
			}
		})
	}
}

// TestTools_RegistryErrorHasCode gives every tool a plain registry error and
// checks that it comes back as a MeshKit error with the tool's own code.
func TestTools_RegistryErrorHasCode(t *testing.T) {
	ctx := context.Background()
	r := &fakeRegistry{err: stderrors.New("dial tcp: connection refused")}
	tests := map[string]struct {
		code string
		call func() error
	}{
		"search_components": {ErrSearchComponentsCode, func() error {
			_, _, err := (&componentHandler{registry: r}).searchComponents(ctx, nil, SearchComponentsIn{Query: "q"})
			return err
		}},
		"get_component": {ErrGetComponentCode, func() error {
			_, _, err := (&componentHandler{registry: r}).getComponent(ctx, nil, GetComponentIn{ID: "c1"})
			return err
		}},
		"validate_component_config": {ErrValidateComponentConfigCode, func() error {
			_, _, err := (&componentHandler{registry: r}).validateComponentConfig(ctx, nil, ValidateComponentConfigIn{ID: "c1", Configuration: map[string]any{}})
			return err
		}},
		"list_models": {ErrListModelsCode, func() error {
			_, _, err := (&modelHandler{registry: r}).listModels(ctx, nil, ListModelsIn{})
			return err
		}},
		"get_model": {ErrGetModelCode, func() error {
			_, _, err := (&modelHandler{registry: r}).getModel(ctx, nil, GetModelIn{ID: "m1"})
			return err
		}},
		"list_relationships": {ErrListRelationshipsCode, func() error {
			_, _, err := (&relationshipHandler{registry: r}).listRelationships(ctx, nil, ListRelationshipsIn{})
			return err
		}},
		"list_designs": {ErrListDesignsCode, func() error {
			_, _, err := (&designHandler{registry: r}).listDesigns(ctx, nil, ListDesignsIn{})
			return err
		}},
		"list_connections": {ErrListConnectionsCode, func() error {
			_, _, err := (&connectionHandler{registry: r}).listConnections(ctx, nil, ListConnectionsIn{})
			return err
		}},
		"list_environments": {ErrListEnvironmentsCode, func() error {
			_, _, err := (&environmentHandler{registry: r}).listEnvironments(ctx, nil, ListEnvironmentsIn{})
			return err
		}},
		"get_cluster": {ErrGetClusterCode, func() error {
			_, _, err := (&clusterHandler{registry: r}).getCluster(ctx, nil, ClusterIDIn{ID: "k1"})
			return err
		}},
		"connect_cluster": {ErrConnectClusterCode, func() error {
			_, _, err := (&clusterHandler{registry: r}).connectCluster(ctx, nil, ClusterIDIn{ID: "k1"})
			return err
		}},
		"disconnect_cluster": {ErrDisconnectClusterCode, func() error {
			_, _, err := (&clusterHandler{registry: r}).disconnectCluster(ctx, nil, ClusterIDIn{ID: "k1"})
			return err
		}},
		"get_cluster_resources": {ErrGetClusterResourcesCode, func() error {
			_, _, err := (&clusterHandler{registry: r}).getClusterResources(ctx, nil, ClusterIDIn{ID: "k1"})
			return err
		}},
		"get_cluster_nodes": {ErrGetClusterNodesCode, func() error {
			_, _, err := (&clusterHandler{registry: r}).getClusterNodes(ctx, nil, ClusterIDIn{ID: "k1"})
			return err
		}},
	}

	names, err := Register(newServer(), r)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	for _, name := range names {
		if _, ok := tests[name]; !ok {
			t.Errorf("tool %q has no case here; add one so its registry error is checked", name)
		}
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			wantError(t, tt.call(), tt.code, "connection refused")
		})
	}
}

func TestRegisterToolsets(t *testing.T) {
	t.Run("empty list registers all toolsets", func(t *testing.T) {
		all, err := Register(newServer(), &fakeRegistry{})
		if err != nil {
			t.Fatalf("Register: %v", err)
		}
		got, err := RegisterToolsets(newServer(), &fakeRegistry{}, nil)
		if err != nil {
			t.Fatalf("RegisterToolsets: %v", err)
		}
		if !slices.Equal(got, all) {
			t.Errorf("got = %v, want %v", got, all)
		}
	})

	t.Run("filters and deduplicates with whitespace and mixed case", func(t *testing.T) {
		got, err := RegisterToolsets(newServer(), &fakeRegistry{}, []string{" Models ", "designs", "models", ""})
		if err != nil {
			t.Fatalf("RegisterToolsets: %v", err)
		}
		want := []string{"list_designs", "list_models", "get_model"}
		if !slices.Equal(got, want) {
			t.Errorf("got = %v, want %v", got, want)
		}
	})

	t.Run("unknown toolset returns ErrUnknownToolsetCode", func(t *testing.T) {
		_, err := RegisterToolsets(newServer(), &fakeRegistry{}, []string{"models", "nonexistent"})
		wantError(t, err, ErrUnknownToolsetCode, "nonexistent")
	})

	t.Run("nil server or nil registry still fails", func(t *testing.T) {
		if _, err := RegisterToolsets(nil, &fakeRegistry{}, []string{"models"}); err == nil {
			t.Fatal("want error for nil server")
		}
		if _, err := RegisterToolsets(newServer(), nil, []string{"models"}); err == nil {
			t.Fatal("want error for nil registry")
		}
	})

	t.Run("each valid toolset registers at least one tool", func(t *testing.T) {
		for _, ts := range ValidToolsets() {
			got, err := RegisterToolsets(newServer(), &fakeRegistry{}, []string{ts})
			if err != nil {
				t.Fatalf("RegisterToolsets(%q): %v", ts, err)
			}
			if len(got) == 0 {
				t.Errorf("toolset %q registered 0 tools", ts)
			}
		}
	})
}

func TestValidToolsets_MatchesToolsets(t *testing.T) {
	sets := toolsets(&fakeRegistry{})
	want := make([]string, 0, len(sets))
	for _, ts := range sets {
		want = append(want, ts.name)
	}
	got := ValidToolsets()
	if !slices.Equal(got, want) {
		t.Errorf("ValidToolsets() = %v, want %v (keep in sync with toolsets())", got, want)
	}
}

func TestToolErrorCodes_Unique(t *testing.T) {
	codes := []string{
		ErrServerRequiredCode,
		ErrRegistryRequiredCode,
		ErrRequiredArgumentCode,
		ErrNegativeArgumentCode,
		ErrSearchComponentsCode,
		ErrGetComponentCode,
		ErrValidateComponentConfigCode,
		ErrComponentSchemaCode,
		ErrListModelsCode,
		ErrGetModelCode,
		ErrListRelationshipsCode,
		ErrUnknownToolsetCode,
	}
	seen := make(map[string]bool, len(codes))
	for _, code := range codes {
		if seen[code] {
			t.Errorf("duplicate error code %q", code)
		}
		seen[code] = true
	}
}
