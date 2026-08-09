package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type summaryPayload struct {
	DailySummary        string         `json:"daily_summary"`
	NewFacts            map[string]any `json:"new_facts"`
	TechnicalDecisions  map[string]any `json:"technical_decisions"`
}

// IndexSummaryFacts parses a daily summary JSON and saves key facts into episodes.
func (m *MemoryManager) IndexSummaryFacts(ctx context.Context, summaryJSON string) error {
	payload, err := parseSummaryJSON(summaryJSON)
	if err != nil {
		// Fallback: store a short excerpt so vector search still has something.
		excerpt := summaryJSON
		if len(excerpt) > 500 {
			excerpt = excerpt[:500]
		}
		return m.AddMemory(ctx, excerpt, "daily_extract")
	}

	if payload.DailySummary != "" {
		if err := m.AddMemory(ctx, payload.DailySummary, "daily_summary"); err != nil {
			return err
		}
	}

	for key, val := range payload.NewFacts {
		text := fmt.Sprintf("%s: %v", key, val)
		if err := m.AddMemory(ctx, text, "user_fact"); err != nil {
			return err
		}
	}

	for key, val := range payload.TechnicalDecisions {
		text := fmt.Sprintf("%s: %v", key, val)
		if err := m.AddMemory(ctx, text, "technical"); err != nil {
			return err
		}
	}

	return nil
}

func parseSummaryJSON(raw string) (*summaryPayload, error) {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)

	var payload summaryPayload
	if err := json.Unmarshal([]byte(cleaned), &payload); err != nil {
		return nil, err
	}
	return &payload, nil
}
