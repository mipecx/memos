package memory

import (
	"context"
	"fmt"
	"strings"
)

// NormalizeCommand maps short aliases to canonical command names.
func NormalizeCommand(input string) string {
	input = strings.TrimSpace(input)
	switch {
	case strings.HasPrefix(input, "/r "):
		return "/remember " + strings.TrimPrefix(input, "/r ")
	case input == "/sd":
		return "/summarize_day"
	case strings.HasPrefix(input, "/rc "):
		return "/recall " + strings.TrimPrefix(input, "/rc ")
	default:
		return input
	}
}

// RememberFact saves a fact to episodes and, when applicable, to user profile.
func RememberFact(ctx context.Context, mem *MemoryManager, store *SQLStore, fact string) (string, error) {
	fact = strings.TrimSpace(fact)
	if fact == "" {
		return "", fmt.Errorf("usage: /remember <fact>  (or /r <fact>)")
	}

	if err := mem.AddMemory(ctx, fact, "remembered"); err != nil {
		return "", fmt.Errorf("saving episode: %w", err)
	}

	if IsProfileSkeleton(fact) {
		if err := store.SaveProfileFact(ctx, ProfileFact{
			Key:            ProfileKeyForFact(fact),
			ValueEncrypted: fact,
			IsPinned:       true,
		}); err != nil {
			return "", fmt.Errorf("saving profile: %w", err)
		}
		return "Saved to long-term memory and user profile.", nil
	}

	return "Saved to long-term memory (episodes).", nil
}
