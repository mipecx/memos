package memory

import "strings"

// IsProfileSkeleton reports whether a /remember fact belongs in user_profile (always-on layer).
func IsProfileSkeleton(fact string) bool {
	lower := strings.ToLower(fact)
	keywords := []string{
		"my name",
		"stack", "language",
		"project", "work on",
	}
	for _, kw := range keywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

// ProfileKeyForFact picks a stable profile key for skeleton facts.
func ProfileKeyForFact(fact string) string {
	lower := strings.ToLower(fact)
	switch {
	case strings.Contains(lower, "name"):
		return "user_name"
	case strings.Contains(lower, "stack") || strings.Contains(lower, "language"):
		return "tech_stack"
	case strings.Contains(lower, "project"):
		return "current_project"
	default:
		return "profile"
	}
}
