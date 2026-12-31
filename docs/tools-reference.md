# MCP tools reference

The server registers these tools (grouped by toolset; see
`internal/tools.ValidToolsets`). Only `list_models`, `get_model`, `search_components`,
and `list_relationships` are wired to a Meshery server today; every other tool returns a
"not implemented" error and says so in its description
(`notImplementedNote` in `internal/tools/tools.go`). Toolsets can be
scoped at startup with `--toolsets` / `MESHERY_MCP_TOOLSETS` — see
[config.md](config.md).

| Tool | Toolset | Status |
|------|---------|--------|
| search_components | components | working |
| get_component | components | stub |
| validate_component_config | components | stub |
| list_connections | connections | stub |
| list_designs | designs | stub |
| list_environments | environments | stub |
| list_models | models | working |
| get_model | models | working |
| list_relationships | relationships | working |
| get_cluster | clusters | stub |
| connect_cluster | clusters | stub |
| disconnect_cluster | clusters | stub |
| get_cluster_resources | clusters | stub |
| get_cluster_nodes | clusters | stub |

Planned scope (design create/retrieve/snapshot, dry-run, performance
tests) is listed in the [README](../README.md#planned-scope); those are
not registered tools yet. See the
[SDK ADR](adr/0001-mcp-sdk-choice.md) for the SDK/protocol decision.

## Drift test

`test/tools_reference_test.go` enumerates the tools the server actually
registers (via `tools.RegisterToolsets` with a stub registry) and fails
if any registered tool is missing from the table above.
