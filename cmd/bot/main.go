// Package main provides the entry point for the Memos CLI application,
// orchestrating the database, LLM client, and memory management subsystems.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	_ "github.com/lib/pq"
	"github.com/mipecx/memos/internal/config"
	"github.com/mipecx/memos/internal/llm"
	"github.com/mipecx/memos/internal/memory"
	"github.com/mipecx/memos/internal/tui"

	tea "github.com/charmbracelet/bubbletea"
)

// main initializes the system components and enters the interactive TUI.
func main() {
	fmt.Println("=== Memos Console MVP Mode Initiated ===")

	cfg := config.Load()

	connStr := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
		cfg.DBUser, cfg.DBPassword, cfg.DBHost, cfg.DBPort, cfg.DBName)

	db, err := sql.Open("postgres", connStr)
	if err != nil {
		log.Fatalf("Database connection error: %v", err)
	}
	defer db.Close()

	store := memory.NewSQLStore(db, []byte(cfg.EncryptionKey))
	ctx := context.Background()
	if err := store.InitTables(ctx); err != nil {
		log.Fatalf("Table initialization error: %v", err)
	}

	teiClient := memory.NewTeiClient(cfg.TEIUrl)
	memManager := memory.NewMemoryManager(store, teiClient)

	var llmClient llm.LLM

	switch cfg.LLMProvider {
	case "gemini":
		fmt.Printf("[LLM] Starting Gemini (%s)\n", cfg.Gemini.ModelName)
		llmClient = llm.NewGeminiClient(cfg.Gemini.APIKey, cfg.Gemini.ModelName)

	case "openai":
		fmt.Printf("[LLM] Starting OpenAI-Compatible API (%s)\n", cfg.OpenAI.ModelName)
		llmClient = llm.NewOpenAIClient(cfg.OpenAI.APIKey, cfg.OpenAI.BaseURL, cfg.OpenAI.ModelName)

	default:
		log.Fatalf("Critical error: unknown LLM provider '%s'", cfg.LLMProvider)
	}

	chatLogManager := memory.NewChatLogManager(db, store, cfg.MaintenanceHour, cfg.MaintenanceMinute)
	fmt.Printf("[System] Daily maintenance window opens at %02d:%02d (local time)\n",
		cfg.MaintenanceHour, cfg.MaintenanceMinute)

	runMaintenance := func() {
		needs, err := chatLogManager.NeedsMaintenance(ctx)
		if err != nil {
			log.Printf("Maintenance check error: %v", err)
			return
		}
		if !needs {
			return
		}
		log.Println("[System] Starting scheduled summarization...")
		if err := chatLogManager.SummarizeAndClear(ctx, llmClient, memManager); err != nil {
			log.Printf("[System] Maintenance error: %v", err)
		} else {
			log.Println("[System] Maintenance completed successfully.")
		}
	}

	if status, err := chatLogManager.MaintenanceStatus(ctx); err != nil {
		log.Printf("Maintenance status error: %v", err)
	} else {
		log.Printf("[System] Maintenance status: %s\n", status)
	}

	runMaintenance()

	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			runMaintenance()
		}
	}()

	p := tea.NewProgram(
		tui.New(ctx, memManager, store, chatLogManager, llmClient),
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	if _, err := p.Run(); err != nil {
		log.Fatal(err)
	}
}
