package memory

import (
	"context"
	"fmt"
	"strings"
)

// BuildChatSystemPrompt assembles the layered prompt for normal chat (not /recall).
//
// Layer 1 — permanent: user_profile + base instruction.
// Layer 2 — operational: today's chat_logs only.
// Episodes are intentionally excluded; use /recall for long-term semantic search.
func BuildChatSystemPrompt(ctx context.Context, store *SQLStore, chatLog *ChatLogManager) (string, error) {
	const base = "You are a personal assistant. Be concise. Never start your response with timestamps, role labels, or prefixes like '[17:05] Assistant:'. Just respond directly."

	var b strings.Builder
	b.WriteString(base)
	b.WriteByte('\n')

	profile, err := store.GetFullProfile(ctx)
	if err != nil {
		return "", err
	}
	if profile != "" {
		b.WriteString("\n=== USER PROFILE (always known) ===\n")
		b.WriteString(profile)
	}

	logs, err := chatLog.GetTodayLogs(ctx)
	if err != nil {
		return "", err
	}
	if len(logs) > 0 {
		b.WriteString("\n=== TODAY'S DIALOG (short-term) ===\n")
		for _, row := range logs {
			role := "User"
			if row.Role == "bot" {
				role = "Assistant"
			}
			fmt.Fprintf(&b, "%s: %s\n", role, row.Content)
		}
	}

	return b.String(), nil
}
