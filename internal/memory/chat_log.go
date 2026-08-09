// Package memory manages the bot's semantic and short-term memory.
package memory

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// ChatMessage represents a decrypted chat interaction from the log.
type ChatMessage struct {
	Role      string
	Content   string
	CreatedAt time.Time
}

// responseGenerator defines the interface for interacting with an LLM.
type responseGenerator interface {
	GenerateResponse(ctx context.Context, systemPrompt, userInput string) (string, error)
}

// ChatLogManager manages short-term message history persisted in the database.
type ChatLogManager struct {
	db                *sql.DB
	store             *SQLStore
	maintenanceHour   int
	maintenanceMinute int
}

// NewChatLogManager creates a manager for short-term chat history.
// maintenanceHour and maintenanceMinute (0-23, 0-59, local time) set when
// unsummarized logs become eligible for daily maintenance.
func NewChatLogManager(db *sql.DB, store *SQLStore, maintenanceHour, maintenanceMinute int) *ChatLogManager {
	return &ChatLogManager{
		db:                db,
		store:             store,
		maintenanceHour:   maintenanceHour,
		maintenanceMinute: maintenanceMinute,
	}
}

func (m *ChatLogManager) maintenanceThreshold(day time.Time) time.Time {
	loc := day.Location()
	return time.Date(
		day.Year(), day.Month(), day.Day(),
		m.maintenanceHour, m.maintenanceMinute, 0, 0, loc,
	)
}

func (m *ChatLogManager) getLastSummaryTime(ctx context.Context) (time.Time, bool, error) {
	var last time.Time
	err := m.db.QueryRowContext(ctx,
		"SELECT created_at FROM daily_summaries ORDER BY created_at DESC LIMIT 1",
	).Scan(&last)
	if err == sql.ErrNoRows {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return last, true, nil
}

func (m *ChatLogManager) getTodaySummary(ctx context.Context) (string, bool, error) {
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var content string
	err := m.db.QueryRowContext(ctx,
		"SELECT summary FROM daily_summaries WHERE created_at >= $1 ORDER BY created_at DESC LIMIT 1",
		startOfDay,
	).Scan(&content)

	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return content, true, nil
}

func (m *ChatLogManager) countUnsummarizedLogs(ctx context.Context, since time.Time, hasSummary bool) (int, error) {
	var count int
	var err error
	if !hasSummary {
		err = m.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM chat_logs").Scan(&count)
	} else {
		err = m.db.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM chat_logs WHERE created_at > $1", since,
		).Scan(&count)
	}
	return count, err
}

// MaintenanceStatus explains why maintenance will or will not run (for startup logs).
func (m *ChatLogManager) MaintenanceStatus(ctx context.Context) (string, error) {
	now := time.Now()
	threshold := m.maintenanceThreshold(now)

	if now.Before(threshold) {
		return fmt.Sprintf(
			"scheduled at %02d:%02d — now %s (will check again every minute after that time)",
			m.maintenanceHour, m.maintenanceMinute, now.Format("15:04"),
		), nil
	}

	lastSummary, hasSummary, err := m.getLastSummaryTime(ctx)
	if err != nil {
		return "", err
	}

	unsummarized, err := m.countUnsummarizedLogs(ctx, lastSummary, hasSummary)
	if err != nil {
		return "", err
	}

	if !hasSummary {
		if unsummarized == 0 {
			return "no chat logs yet", nil
		}
		return fmt.Sprintf("%d message(s) waiting for first summary", unsummarized), nil
	}

	return fmt.Sprintf(
		"%d message(s) in log, last summary on %s — maintenance due",
		unsummarized, lastSummary.Format("2006-01-02"),
	), nil
}

// AppendLog persists a new chat message to the database after encrypting its content.
func (m *ChatLogManager) AppendLog(ctx context.Context, role, content string) error {
	encryptedContent, err := m.store.Encrypt(content)
	if err != nil {
		return fmt.Errorf("failed to encrypt chat log: %w", err)
	}

	at := time.Now()
	query := `INSERT INTO chat_logs (role, content_encrypted, created_at) VALUES ($1, $2, $3)`
	_, err = m.db.ExecContext(ctx, query, role, encryptedContent, at)
	if err != nil {
		return fmt.Errorf("failed to insert chat log: %w", err)
	}

	return nil
}

func (m *ChatLogManager) queryLogs(ctx context.Context, query string, arg any) ([]ChatMessage, error) {
	var rows *sql.Rows
	var err error
	if arg != nil {
		rows, err = m.db.QueryContext(ctx, query, arg)
	} else {
		rows, err = m.db.QueryContext(ctx, query)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to query chat logs: %w", err)
	}
	defer rows.Close()

	var messages []ChatMessage
	for rows.Next() {
		var msg ChatMessage
		var encryptedContent []byte

		if err := rows.Scan(&msg.Role, &encryptedContent, &msg.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan chat log row: %w", err)
		}

		decryptedContent, err := m.store.Decrypt(encryptedContent)
		if err != nil {
			continue
		}
		msg.Content = decryptedContent
		messages = append(messages, msg)
	}

	return messages, nil
}

// GetTodayLogs returns chat messages from the current calendar day (operational memory).
func (m *ChatLogManager) GetTodayLogs(ctx context.Context) ([]ChatMessage, error) {
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	return m.queryLogs(ctx, `
        SELECT role, content_encrypted, created_at FROM (
            SELECT role, content_encrypted, created_at
            FROM chat_logs
            WHERE created_at >= $1
            ORDER BY created_at DESC
            LIMIT 50
        ) sub ORDER BY created_at ASC`, startOfDay)
}

// GetRecentLogs retrieves the message history from the last 24 hours (used by maintenance).
func (m *ChatLogManager) GetRecentLogs(ctx context.Context) ([]ChatMessage, error) {
	dayAgo := time.Now().Add(-24 * time.Hour)
	return m.queryLogs(ctx, `
		SELECT role, content_encrypted, created_at
		FROM chat_logs
		WHERE created_at >= $1
		ORDER BY created_at ASC`, dayAgo)
}

func (m *ChatLogManager) getAllLogs(ctx context.Context) ([]ChatMessage, error) {
	return m.queryLogs(ctx, `
		SELECT role, content_encrypted, created_at
		FROM chat_logs
		ORDER BY created_at ASC`, nil)
}

// ClearOldLogs purges the chat_logs table.
func (m *ChatLogManager) ClearOldLogs(ctx context.Context) error {
	query := `TRUNCATE TABLE chat_logs`
	_, err := m.db.ExecContext(ctx, query)
	if err != nil {
		query = `DELETE FROM chat_logs`
		_, err = m.db.ExecContext(ctx, query)
	}
	return err
}

// SummarizeAndClear compresses chat_logs into daily_summaries (chronicle) and clears operational logs.
// If mem is set, extracted facts are saved into episodes for semantic /recall.
func (m *ChatLogManager) SummarizeAndClear(ctx context.Context, llmClient responseGenerator, mem *MemoryManager) error {
	logs, err := m.getAllLogs(ctx)
	if err != nil || len(logs) == 0 {
		return err
	}

	var logBuffer strings.Builder
	for _, l := range logs {
		fmt.Fprintf(&logBuffer, "[%s] %s: %s\n", l.CreatedAt.Format("15:04"), l.Role, l.Content)
	}

	existingSummary, exists, err := m.getTodaySummary(ctx)
	if err != nil {
		return err
	}

	var input, summaryPrompt string
	if exists {
		input = fmt.Sprintf("Existing summary:\n%s\n\nNew logs:\n%s\n", existingSummary, logBuffer.String())
		summaryPrompt = "You have an existing summary and new chat logs. Merge them into one updated JSON summary in the same format with fields: daily_summary, new_facts, technical_decisions."
	} else {
		input = logBuffer.String()
		summaryPrompt = "Analyze this chat log. Extract: 1. A brief daily summary. 2. New facts about the user. 3. Technical decisions. Return strictly in JSON format."
	}

	summary, err := llmClient.GenerateResponse(ctx, summaryPrompt, input)
	if err != nil {
		return fmt.Errorf("summarization error: %w", err)
	}

	if exists {
		err = m.store.UpdateDailySummary(ctx, summary)
	} else {
		err = m.store.SaveDailySummary(ctx, summary)
	}
	if err != nil {
		return fmt.Errorf("failed to save summary: %w", err)
	}

	if mem != nil {
		if err := mem.IndexSummaryFacts(ctx, summary); err != nil {
			return fmt.Errorf("summary saved but episode indexing failed: %w", err)
		}
	}

	return m.ClearOldLogs(ctx)
}

// NeedsMaintenance reports whether the daily summarization should run.
// It runs at most once per calendar day after the configured time, if chat_logs are non-empty
// and today's summary has not been written yet.
func (m *ChatLogManager) NeedsMaintenance(ctx context.Context) (bool, error) {
	now := time.Now()
	if now.Before(m.maintenanceThreshold(now)) {
		return false, nil
	}

	var logCount int
	if err := m.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM chat_logs").Scan(&logCount); err != nil {
		return false, err
	}
	if logCount == 0 {
		return false, nil
	}

	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var oldCount int
	if err := m.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM chat_logs WHERE created_at < $1`, startOfDay).Scan(&oldCount); err != nil {
		return false, err
	}

	return oldCount > 0, nil
}
