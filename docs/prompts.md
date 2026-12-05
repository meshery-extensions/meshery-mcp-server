# MCP Prompts

The Meshery MCP server registers guided infrastructure workflow prompts via `internal/prompts/prompts.go`:

- **`design_infrastructure`** (required argument: `goal`): Guides the AI to design a Meshery infrastructure configuration using `search_components` and `list_models`.
- **`troubleshoot_workload`** (required argument: `target`): Guides the AI to inspect Meshery component definitions, relationships, and cluster connections for a target workload or namespace.
