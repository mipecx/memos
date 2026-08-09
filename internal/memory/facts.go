package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

var keywords = []string{"i use", "my project", "i work on", "i decided", "i will", "i like"}

func ShouldExtractFacts(input string) bool {
	if len(input) > 100 {
		return true
	}
	for _, i := range keywords {
		if strings.Contains(input, i) {
			return true
		}
	}
	return false
}

func ExtractFacts(ctx context.Context, input string, llmClient responseGenerator) ([]string, error) {
	sysPrompt := "Extract facts (up to 10) about the user from this message. Return only a JSON array of strings, no markdown, no explanation. Example: [\"fact 1\", \"fact 2\"]"

	result, err := llmClient.GenerateResponse(ctx, sysPrompt, input)
	if err != nil {
		return nil, fmt.Errorf("error extracting facts: %w", err)
	}

	result = strings.TrimSpace(result)
	result = strings.TrimPrefix(result, "```json")
	result = strings.TrimPrefix(result, "```")
	result = strings.TrimSuffix(result, "```")
	result = strings.TrimSpace(result)

	var facts []string
	if err := json.Unmarshal([]byte(result), &facts); err != nil {
		return nil, fmt.Errorf("failed to parse facts JSON: %w", err)
	}

	return facts, nil
}
