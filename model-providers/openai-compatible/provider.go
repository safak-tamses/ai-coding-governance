// Package openaicompatible is the model provider adapter for OpenAI-compatible (Layer 1 — inference),
// kept strictly separate from Layer 2 agent runtimes (ADR-002).
//
// Generic adapter for any OpenAI-compatible endpoint.
//
// A provider is registered for model allowlist, endpoint routing, token/cost
// telemetry and data classification — it is NOT a tool-execution boundary.
//
// Scaffold.
package openaicompatible

// ProviderID identifies this model provider.
const ProviderID = "openai-compatible"

// Endpoint is a placeholder descriptor for the provider connection.
type Endpoint struct {
	BaseURL        string
	RequiresAPIKey bool
}
