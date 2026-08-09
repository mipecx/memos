package tui

import (
	"fmt"
	"strings"
)

const (
	placeholderDefault = "Message…  ↵ send  ⌥↵ newline  /r /rc /sd"
	placeholderFacts   = "Save facts: 1,2 / all / n"
)

func formatSuggestedFacts(facts []string) string {
	var b strings.Builder
	b.WriteString("Suggested facts to remember:\n")
	for i, f := range facts {
		fmt.Fprintf(&b, "  %d. %s\n", i+1, f)
	}
	b.WriteString("Save? (1,2,... / all / n)")
	return b.String()
}

// selectedFacts parses user choice against a 1-based numbered list.
// Returns nil when the user skips ("n" or empty selection).
func selectedFacts(choice string, facts []string) []string {
	choice = strings.TrimSpace(strings.ToLower(choice))
	switch choice {
	case "", "n":
		return nil
	case "all":
		return append([]string(nil), facts...)
	default:
		nums := strings.Split(choice, ",")
		var out []string
		for j, f := range facts {
			num := fmt.Sprintf("%d", j+1)
			for _, n := range nums {
				if strings.TrimSpace(n) == num {
					out = append(out, f)
					break
				}
			}
		}
		return out
	}
}
