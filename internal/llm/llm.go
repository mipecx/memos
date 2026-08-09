// Package llm defines the LLM provider interface and its implementations.
package llm

import "context"

// LLM is the common interface implemented by all supported providers.
type LLM interface {
	GenerateResponse(ctx context.Context, systemPrompt, userInput string) (string, error)
}
