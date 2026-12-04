# Architecture, Scope Alignment, and Auth Configuration

## 1. Scope Alignment with Meshery API Constraints (#57)
- Tools whose Meshery backend endpoints are not yet wired carry `notImplementedNote` in their MCP tool description so clients do not rely on stubbed responses.
- Read-only registry domains currently defined in `internal/tools/` are `components`, `models`, `relationships`, and `designs` (with `connections`, `environments`, and `performance` planned).

## 2. Authentication and Single-Instance Configuration (Multi-Instance Not Yet Implemented, #13)
- **Meshery Instance Targeting:** Configure `MESHERY_SERVER_URL` and `MESHERY_API_TOKEN` via environment variables (neither has a CLI flag; currently one target per process).
- **Planned Multi-Instance Support:** Named contexts (`mcp-config.yaml`), `list_contexts`, and `switch_context` are not yet implemented.
- **Transport Modes:** `stdio` (local) and `http` (loopback-only Streamable HTTP with `MESHERY_MCP_ACCESS_KEY`).

## 3. Layer5 Cloud OAuth Readiness (#66)
- Loopback HTTP enforcement in `internal/config/config.go` (`isLoopback`) prevents unauthenticated remote exposure until Layer5 Cloud OAuth 2.1 / MCP authorization is wired for non-loopback listeners.
