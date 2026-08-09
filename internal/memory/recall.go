package memory

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// RecallHit is a single piece of memory matched during recall.
type RecallHit struct {
	Source    string
	Snippet   string
	CreatedAt time.Time
}

var recallStopwords = map[string]bool{
	"the": true, "a": true, "an": true, "i": true, "my": true, "did": true, "do": true,
	"say": true, "said": true, "about": true, "what": true, "when": true, "where": true,
	"you": true, "your": true, "we": true, "they": true, "he": true, "she": true,
	"me": true, "of": true, "to": true, "is": true, "it": true, "that": true,
}

// DailySummary is a stored daily chat summary (chronicle).
type DailySummary struct {
	ID        int
	Summary   string
	CreatedAt time.Time
}

func extractRecallTerms(query string) []string {
	query = strings.ToLower(strings.TrimSpace(query))
	query = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsSpace(r) {
			return r
		}
		return ' '
	}, query)

	var terms []string
	for _, word := range strings.Fields(query) {
		if len([]rune(word)) < 3 {
			continue
		}
		if recallStopwords[word] {
			continue
		}
		terms = append(terms, word)
	}
	return terms
}

// HasRecallableMemory reports whether chronicle or episodes exist.
func HasRecallableMemory(ctx context.Context, store *SQLStore) (bool, error) {
	var episodeCount, summaryCount int
	if err := store.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM episodes").Scan(&episodeCount); err != nil {
		return false, err
	}
	if err := store.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM daily_summaries").Scan(&summaryCount); err != nil {
		return false, err
	}
	return episodeCount+summaryCount > 0, nil
}

// ListRecentDailySummaries returns the most recent daily summaries.
func (s *SQLStore) ListRecentDailySummaries(ctx context.Context, limit int) ([]DailySummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, summary, created_at
		FROM daily_summaries
		ORDER BY created_at DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to list daily summaries: %w", err)
	}
	defer rows.Close()

	var out []DailySummary
	for rows.Next() {
		var ds DailySummary
		if err := rows.Scan(&ds.ID, &ds.Summary, &ds.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan daily summary: %w", err)
		}
		out = append(out, ds)
	}
	return out, rows.Err()
}

// SearchDailySummaries finds chronicle entries via SQL ILIKE on keywords.
func (s *SQLStore) SearchDailySummaries(ctx context.Context, terms []string, limit int) ([]DailySummary, error) {
	if len(terms) == 0 {
		return s.ListRecentDailySummaries(ctx, limit)
	}

	var (
		conditions []string
		args       []any
	)
	for i, term := range terms {
		conditions = append(conditions, fmt.Sprintf("summary ILIKE $%d", i+1))
		args = append(args, "%"+term+"%")
	}
	args = append(args, limit)

	query := fmt.Sprintf(`
		SELECT id, summary, created_at
		FROM daily_summaries
		WHERE %s
		ORDER BY created_at DESC
		LIMIT $%d`, strings.Join(conditions, " OR "), len(args))

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to search daily summaries: %w", err)
	}
	defer rows.Close()

	var out []DailySummary
	for rows.Next() {
		var ds DailySummary
		if err := rows.Scan(&ds.ID, &ds.Summary, &ds.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan daily summary: %w", err)
		}
		out = append(out, ds)
	}
	return out, rows.Err()
}

// RecallContext holds the two recall layers before LLM synthesis.
type RecallContext struct {
	Chronicle []DailySummary
	Episodes  []Episode
}

// BuildRecallContext runs chronicle (ILIKE) + episode (vector) search.
func BuildRecallContext(ctx context.Context, query string, mem *MemoryManager, store *SQLStore, limit int) (*RecallContext, error) {
	terms := extractRecallTerms(query)

	chronicle, err := store.SearchDailySummaries(ctx, terms, limit)
	if err != nil {
		return nil, err
	}

	episodes, err := mem.SearchRelevantMemory(ctx, query, limit)
	if err != nil {
		return nil, err
	}

	return &RecallContext{Chronicle: chronicle, Episodes: episodes}, nil
}

func formatRecallArchive(rc *RecallContext) string {
	var b strings.Builder

	if len(rc.Chronicle) > 0 {
		b.WriteString("=== CHRONICLE (daily_summaries) ===\n")
		for _, ds := range rc.Chronicle {
			fmt.Fprintf(&b, "[%s]\n%s\n\n", ds.CreatedAt.Format("2006-01-02 Mon"), ds.Summary)
		}
	}

	if len(rc.Episodes) > 0 {
		b.WriteString("=== FACTS (episodes, semantic) ===\n")
		for _, ep := range rc.Episodes {
			tag := ep.Tag
			if tag == "" {
				tag = "fact"
			}
			fmt.Fprintf(&b, "- [%s] %s\n", tag, ep.ContentEncrypted)
		}
	}

	return b.String()
}

type recallLLM interface {
	GenerateResponse(ctx context.Context, systemPrompt, userInput string) (string, error)
}

// RecallAnswer runs two-layer recall (chronicle + episodes) and synthesizes an answer via LLM.
func RecallAnswer(ctx context.Context, query string, mem *MemoryManager, store *SQLStore, llmClient recallLLM) (string, error) {
	hasData, err := HasRecallableMemory(ctx, store)
	if err != nil {
		return "", err
	}
	if !hasData {
		return "", nil
	}

	rc, err := BuildRecallContext(ctx, query, mem, store, 5)
	if err != nil {
		return "", err
	}

	// If ILIKE found nothing, still offer recent chronicle so the LLM can navigate by date.
	if len(rc.Chronicle) == 0 {
		recent, err := store.ListRecentDailySummaries(ctx, 3)
		if err != nil {
			return "", err
		}
		rc.Chronicle = recent
	}

	archive := formatRecallArchive(rc)
	if strings.TrimSpace(archive) == "" {
		return "", nil
	}

	systemPrompt := "You are a memory recall assistant. The archive has two layers: " +
		"CHRONICLE (what happened on which days) and FACTS (detailed knowledge). " +
		"Answer using ONLY this archive. If nothing is relevant, say so honestly. Be concise."

	userInput := fmt.Sprintf("Question: %s\n\n%s", query, archive)
	return llmClient.GenerateResponse(ctx, systemPrompt, userInput)
}
