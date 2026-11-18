// Package lmstudio is the model provider adapter for LM Studio (Layer 1 — inference),
// kept strictly separate from Layer 2 agent runtimes (ADR-002).
//
// Local model runtime.
//
// A provider is registered for model allowlist, endpoint routing, token/cost
// telemetry and data classification — it is NOT a tool-execution boundary.
//
// Scaffold.
package lmstudio

// ProviderID identifies this model provider.
const ProviderID = "lm-studio"

// Endpoint is a placeholder descriptor for the provider connection.
type Endpoint struct {
	BaseURL        string
	RequiresAPIKey bool
}
