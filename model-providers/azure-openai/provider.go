// Package azureopenai is the model provider adapter for Azure OpenAI (Layer 1 — inference),
// kept strictly separate from Layer 2 agent runtimes (ADR-002).
//
// Cloud inference provider.
//
// A provider is registered for model allowlist, endpoint routing, token/cost
// telemetry and data classification — it is NOT a tool-execution boundary.
//
// Scaffold.
package azureopenai

// ProviderID identifies this model provider.
const ProviderID = "azure-openai"

// Endpoint is a placeholder descriptor for the provider connection.
type Endpoint struct {
	BaseURL        string
	RequiresAPIKey bool
}
