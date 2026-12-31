# Architecture and Scope Alignment

## 1. Scope Alignment with Meshery API Constraints (#57)
- Tools whose Meshery backend endpoints are not yet wired carry `notImplementedNote` in their MCP tool description so clients do not rely on stubbed responses.
- Toolsets currently defined in `internal/tools/` are `components`, `connections`, `designs`, `environments`, `models`, `relationships`, and `clusters` (see `ValidToolsets`); most of their tools are still stubs, and only `list_models`, `get_model`, `list_relationships`, and `search_components` are documented as working in the README. There is no `performance` toolset yet.

## 2. Authentication and Single-Instance Configuration (Multi-Instance Not Yet Implemented, #13)
- Meshery Instance Targeting: Configure `MESHERY_SERVER_URL` (or `meshery.url` in the config file) and `MESHERY_API_TOKEN` (environment only, never the config file); neither has a CLI flag, and there is currently one target per process. See [config.md](config.md).
- Planned Multi-Instance Support: Named contexts (`mcp-config.yaml`), `list_contexts`, and `switch_context` are not yet implemented.
- Transport Modes: `stdio` (local) and `http` (loopback-only Streamable HTTP with `MESHERY_MCP_ACCESS_KEY`).

## 3. Layer5 Cloud OAuth Readiness (#66)
- Loopback HTTP enforcement in `internal/config/config.go` (`isLoopback`), plus the required `MESHERY_MCP_ACCESS_KEY` on every HTTP request, prevents unauthenticated remote exposure until Layer5 Cloud OAuth 2.1 / MCP authorization is wired for non-loopback listeners.
