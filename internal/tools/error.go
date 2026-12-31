package tools

import (
	"fmt"
	"strings"

	"github.com/meshery/meshkit/errors"
)

const (
	ErrServerRequiredCode    = "meshery-mcp-server-1000"
	ErrRegistryRequiredCode  = "meshery-mcp-server-1001"
	ErrRequiredArgumentCode  = "meshery-mcp-server-1002"
	ErrNegativeArgumentCode  = "meshery-mcp-server-1003"
	ErrSearchComponentsCode  = "meshery-mcp-server-1004"
	ErrGetComponentCode      = "meshery-mcp-server-1005"
	ErrListModelsCode        = "meshery-mcp-server-1006"
	ErrGetModelCode          = "meshery-mcp-server-1007"
	ErrListRelationshipsCode = "meshery-mcp-server-1008"
	ErrUnknownToolsetCode    = "meshery-mcp-server-1028"

	ErrGetClusterCode              = "meshery-mcp-server-1030"
	ErrConnectClusterCode          = "meshery-mcp-server-1031"
	ErrDisconnectClusterCode       = "meshery-mcp-server-1032"
	ErrGetClusterResourcesCode     = "meshery-mcp-server-1033"
	ErrGetClusterNodesCode         = "meshery-mcp-server-1034"
	ErrListConnectionsCode         = "meshery-mcp-server-1035"
	ErrListDesignsCode             = "meshery-mcp-server-1036"
	ErrListEnvironmentsCode        = "meshery-mcp-server-1037"
	ErrValidateComponentConfigCode = "meshery-mcp-server-1038"
	ErrComponentSchemaCode         = "meshery-mcp-server-1039"

	ErrParseComponentSchemaCode = "meshery-mcp-server-1041"
	ErrSchemaPathNotFoundCode   = "meshery-mcp-server-1042"
)

// ErrValidateComponentConfig is returned when the registry fails to get a component
// for configuration validation.
func ErrValidateComponentConfig(err error, id string) error {
	return errors.New(ErrValidateComponentConfigCode, errors.Alert,
		[]string{"Unable to retrieve component for configuration validation"},
		[]string{fmt.Sprintf("Getting component %q failed: %v", id, err)},
		[]string{"The component does not exist, or the Meshery server returned an error or could not be reached"},
		[]string{"Check the component ID with search_components, and that the Meshery server is reachable"})
}

// ErrComponentSchema is returned when a component schema cannot be decoded, compiled,
// or evaluated safely.
func ErrComponentSchema(id string) error {
	return errors.New(ErrComponentSchemaCode, errors.Alert,
		[]string{"Unable to validate component configuration"},
		[]string{fmt.Sprintf("The schema for component %q could not be compiled or evaluated", id)},
		[]string{"The schema is missing, malformed, uses an unsupported dialect, requires an external reference, or contains a cyclic reference"},
		[]string{"Provide a valid component schema with references contained in that schema"})
}

// fromRegistry returns a registry error to the AI. A MeshKit error already
// describes the failure with its own code, cause and remedy, so it is
// returned unchanged; wrapping it would repeat and contradict that text. Any
// other error is wrapped with wrap, so the AI still gets a cause and a remedy.
func fromRegistry(err error, wrap func(error) error) error {
	if _, ok := errors.Is(err); ok {
		return err
	}
	return wrap(err)
}

// ErrServerRequired is returned when Register is called without an MCP server.
func ErrServerRequired() error {
	return errors.New(ErrServerRequiredCode, errors.Alert,
		[]string{"MCP server is required to register tools"},
		[]string{"tools.Register was called with a nil *mcp.Server"},
		[]string{"The server was not constructed before registering tools"},
		[]string{"Construct the MCP server before calling tools.Register"})
}

// ErrRegistryRequired is returned when Register is called without a Registry.
func ErrRegistryRequired() error {
	return errors.New(ErrRegistryRequiredCode, errors.Alert,
		[]string{"Meshery registry is required to register tools"},
		[]string{"tools.Register was called with a nil Registry"},
		[]string{"The Meshery registry implementation was not constructed or not passed in"},
		[]string{"Pass a tools.Registry implementation to tools.Register"})
}

// ErrRequiredArgument is returned to the AI when a tool argument that must
// not be empty is empty. The input schema only checks that it is present.
func ErrRequiredArgument(argument string) error {
	return errors.New(ErrRequiredArgumentCode, errors.Alert,
		[]string{"Required tool argument is empty"},
		[]string{fmt.Sprintf("The %q argument must not be empty", argument)},
		[]string{"The tool was called with an empty value for a required argument"},
		[]string{fmt.Sprintf("Call the tool again with a non-empty %q", argument)})
}

// ErrNegativeArgument is returned to the AI when a numeric tool argument is negative.
func ErrNegativeArgument(argument string, value int) error {
	return errors.New(ErrNegativeArgumentCode, errors.Alert,
		[]string{"Tool argument must not be negative"},
		[]string{fmt.Sprintf("The %q argument is %d", argument, value)},
		[]string{"The tool was called with a negative number"},
		[]string{fmt.Sprintf("Call the tool again with %q set to 0 or more, or leave it out", argument)})
}

// ErrSearchComponents is returned when the registry fails to search components.
func ErrSearchComponents(err error) error {
	return errors.New(ErrSearchComponentsCode, errors.Alert,
		[]string{"Unable to search components"},
		[]string{fmt.Sprintf("Searching components failed: %v", err)},
		[]string{"The Meshery server returned an error or could not be reached"},
		[]string{"Check that the Meshery server is running and reachable, then try again"})
}

// ErrGetComponent is returned when the registry fails to get a component.
func ErrGetComponent(err error, id string) error {
	return errors.New(ErrGetComponentCode, errors.Alert,
		[]string{"Unable to get component"},
		[]string{fmt.Sprintf("Getting component %q failed: %v", id, err)},
		[]string{"The component does not exist, or the Meshery server returned an error or could not be reached"},
		[]string{"Check the component ID with search_components, and that the Meshery server is reachable"})
}

// ErrParseComponentSchema is returned when a component's schema is not valid JSON.
func ErrParseComponentSchema(err error, id string) error {
	return errors.New(ErrParseComponentSchemaCode, errors.Alert,
		[]string{"Unable to read the component's schema"},
		[]string{fmt.Sprintf("Reading the JSON Schema of component %q failed: %v", id, err)},
		[]string{"The component definition in the Meshery registry has a schema that is not valid JSON"},
		[]string{"Use another version of the component, or fix its definition and register it again"})
}

// ErrSchemaPathNotFound is returned to the AI when field, the last part of the
// path it asked for, does not exist under parent. available lists the fields
// that do. Paths are not printed with %q, which would double the backslashes
// in them.
func ErrSchemaPathNotFound(field, parent string, available []string) error {
	place := "at the top level"
	if parent != "" {
		place = fmt.Sprintf(`under "%s"`, parent)
	}
	hint := "It has no fields"
	if len(available) > 0 {
		hint = "Available fields: " + strings.Join(available, ", ")
	}
	return errors.New(ErrSchemaPathNotFoundCode, errors.Alert,
		[]string{"Schema path not found"},
		[]string{fmt.Sprintf(`"%s" was not found %s. %s`, field, place, hint)},
		[]string{"The path is misspelled, or the component does not have that field"},
		[]string{"Call the tool again with the full path from the top level, or without a path to start from the top"})
}

// ErrListModels is returned when the registry fails to list models.
func ErrListModels(err error) error {
	return errors.New(ErrListModelsCode, errors.Alert,
		[]string{"Unable to list models"},
		[]string{fmt.Sprintf("Listing models failed: %v", err)},
		[]string{"The Meshery server returned an error or could not be reached"},
		[]string{"Check that the Meshery server is running and reachable, then try again"})
}

// ErrGetModel is returned when the registry fails to get a model.
func ErrGetModel(err error, id string) error {
	return errors.New(ErrGetModelCode, errors.Alert,
		[]string{"Unable to get model"},
		[]string{fmt.Sprintf("Getting model %q failed: %v", id, err)},
		[]string{"The model does not exist, or the Meshery server returned an error or could not be reached"},
		[]string{"Check the model ID with list_models, and that the Meshery server is reachable"})
}

// ErrListRelationships is returned when the registry fails to list relationships.
func ErrListRelationships(err error) error {
	return errors.New(ErrListRelationshipsCode, errors.Alert,
		[]string{"Unable to list relationships"},
		[]string{fmt.Sprintf("Listing relationships failed: %v", err)},
		[]string{"The Meshery server returned an error or could not be reached"},
		[]string{"Check that the Meshery server is running and reachable, then try again"})
}

// ErrGetCluster is returned when the registry fails to get a cluster.
func ErrGetCluster(err error, id string) error {
	return errors.New(ErrGetClusterCode, errors.Alert,
		[]string{"Unable to get cluster"},
		[]string{fmt.Sprintf("Getting cluster %q failed: %v", id, err)},
		[]string{"The cluster does not exist, or the Meshery server returned an error or could not be reached"},
		[]string{"Check the cluster ID with list_connections, and that the Meshery server is reachable"})
}

// ErrConnectCluster is returned when the registry fails to connect a cluster.
func ErrConnectCluster(err error, id string) error {
	return errors.New(ErrConnectClusterCode, errors.Alert,
		[]string{"Unable to connect cluster"},
		[]string{fmt.Sprintf("Connecting cluster %q failed: %v", id, err)},
		[]string{"The cluster does not exist, or the Meshery server returned an error or could not be reached"},
		[]string{"Check the cluster ID with list_connections, and that the Meshery server is reachable"})
}

// ErrDisconnectCluster is returned when the registry fails to disconnect a cluster.
func ErrDisconnectCluster(err error, id string) error {
	return errors.New(ErrDisconnectClusterCode, errors.Alert,
		[]string{"Unable to disconnect cluster"},
		[]string{fmt.Sprintf("Disconnecting cluster %q failed: %v", id, err)},
		[]string{"The cluster does not exist, or the Meshery server returned an error or could not be reached"},
		[]string{"Check the cluster ID with list_connections, and that the Meshery server is reachable"})
}

// ErrGetClusterResources is returned when the registry fails to list a cluster's resources.
func ErrGetClusterResources(err error, id string) error {
	return errors.New(ErrGetClusterResourcesCode, errors.Alert,
		[]string{"Unable to get cluster resources"},
		[]string{fmt.Sprintf("Getting resources of cluster %q failed: %v", id, err)},
		[]string{"The cluster does not exist, or the Meshery server returned an error or could not be reached"},
		[]string{"Check the cluster ID with list_connections, and that the Meshery server is reachable"})
}

// ErrGetClusterNodes is returned when the registry fails to list a cluster's nodes.
func ErrGetClusterNodes(err error, id string) error {
	return errors.New(ErrGetClusterNodesCode, errors.Alert,
		[]string{"Unable to get cluster nodes"},
		[]string{fmt.Sprintf("Getting nodes of cluster %q failed: %v", id, err)},
		[]string{"The cluster does not exist, or the Meshery server returned an error or could not be reached"},
		[]string{"Check the cluster ID with list_connections, and that the Meshery server is reachable"})
}

// ErrListConnections is returned when the registry fails to list connections.
func ErrListConnections(err error) error {
	return errors.New(ErrListConnectionsCode, errors.Alert,
		[]string{"Unable to list connections"},
		[]string{fmt.Sprintf("Listing connections failed: %v", err)},
		[]string{"The Meshery server returned an error or could not be reached"},
		[]string{"Check that the Meshery server is running and reachable, then try again"})
}

// ErrListDesigns is returned when the registry fails to list designs.
func ErrListDesigns(err error) error {
	return errors.New(ErrListDesignsCode, errors.Alert,
		[]string{"Unable to list designs"},
		[]string{fmt.Sprintf("Listing designs failed: %v", err)},
		[]string{"The Meshery server returned an error or could not be reached"},
		[]string{"Check that the Meshery server is running and reachable, then try again"})
}

// ErrListEnvironments is returned when the registry fails to list environments.
func ErrListEnvironments(err error) error {
	return errors.New(ErrListEnvironmentsCode, errors.Alert,
		[]string{"Unable to list environments"},
		[]string{fmt.Sprintf("Listing environments failed: %v", err)},
		[]string{"The Meshery server returned an error or could not be reached"},
		[]string{"Check that the Meshery server is running and reachable, then try again"})
}

// ErrUnknownToolset is returned when RegisterToolsets is given an unrecognized toolset name.
func ErrUnknownToolset(name string) error {
	return errors.New(ErrUnknownToolsetCode, errors.Alert,
		[]string{"Unknown MCP toolset"},
		[]string{fmt.Sprintf("Toolset %q is not recognized", name)},
		[]string{"An unsupported toolset name was passed to tools.RegisterToolsets"},
		[]string{"Use one of: " + strings.Join(ValidToolsets(), ", ")})
}
