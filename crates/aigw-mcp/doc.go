// Package aigwmcp — MCP server exposing the canonical tool set to agents.
//
// Serves workspace.*, process.*, git.*, quality.* and policy.* tools over MCP and validates each call against its JSON Schema before routing. MCP is the common interface, not the sole enforcement mechanism (ADR-003).
//
// Scaffold package: the exported surface is a stable placeholder; the
// implementation lands in the phase that owns this module (see root README).
package aigwmcp

// CrateID is surfaced by `aigw doctor` for version/compatibility reporting.
const CrateID = "aigw-mcp"
