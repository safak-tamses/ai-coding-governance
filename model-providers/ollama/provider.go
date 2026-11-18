// Package ollama is the model provider adapter for Ollama (Layer 1 — inference),
// kept strictly separate from Layer 2 agent runtimes (ADR-002).
//
// Local model runtime; reached through Continue/Cline/custom harness, not via a dedicated filesystem interceptor (master plan §2.2).
//
// A provider is registered for model allowlist, endpoint routing, token/cost
// telemetry and data classification — it is NOT a tool-execution boundary.
//
// Scaffold.
package ollama

// ProviderID identifies this model provider.
const ProviderID = "ollama"

// Endpoint is a placeholder descriptor for the provider connection.
type Endpoint struct {
	BaseURL        string
	RequiresAPIKey bool
}
