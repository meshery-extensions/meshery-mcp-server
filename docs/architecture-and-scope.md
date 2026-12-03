# Architecture, Scope Alignment, and Auth Configuration

## 1. Scope Alignment with Meshery API Constraints (#57)
- Tools whose Meshery backend endpoints are not yet wired carry `notImplementedNote` in their MCP tool description so clients do not rely on stubbed responses.
- Read-only registry domains (`components`, `models`, `relationships`, `designs`, `connections`, `environments`, `performance`) are isolated behind narrow interfaces in `internal/tools/`.

## 2. Authentication, Configuration, and Multi-Instance Support (#13)
- **Meshery Instance Targeting:** Configure `MESHERY_URL` and `MESHERY_TOKEN` (or CLI flags) to target any Meshery server instance.
- **Transport Modes:** `stdio` (local) and `http` (loopback-only Streamable HTTP with `MESHERY_MCP_ACCESS_KEY`).

## 3. Layer5 Cloud OAuth Readiness (#66)
- Loopback HTTP enforcement in `internal/config/config.go` (`isLoopback`) prevents unauthenticated remote exposure until Layer5 Cloud OAuth 2.1 / MCP authorization is wired for non-loopback listeners.
