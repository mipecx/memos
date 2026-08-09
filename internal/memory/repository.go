package memory

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

// Episode is a single memory episode.
type Episode struct {
	ID               string
	ContentEncrypted string
	Tag              string
	CreatedAt        int64
}

// MemoryManager integrates the store and the embedding client.
type MemoryManager struct {
	store *SQLStore
	tei   *TeiClient
}

// NewMemoryManager creates a memory manager backed by the given store and embedding client.
func NewMemoryManager(store *SQLStore, tei *TeiClient) *MemoryManager {
	return &MemoryManager{
		store: store,
		tei:   tei,
	}
}

// Store persists memory episodes.
type Store interface {
	SaveEpisode(ctx context.Context, e Episode, embedding []float32) error
	GetRelevantContext(ctx context.Context, queryEmbedding []float32, limit int) ([]Episode, error)
}

// AddMemory embeds, encrypts, and stores a new memory episode.
func (m *MemoryManager) AddMemory(ctx context.Context, text string, tag string) error {
	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		return fmt.Errorf("failed to generate random id: %w", err)
	}
	id := hex.EncodeToString(idBytes)

	embedding, err := m.tei.GetEmbedding(ctx, text)
	if err != nil {
		return fmt.Errorf("failed to get embedding for new memory: %w", err)
	}

	ep := Episode{
		ID:               id,
		ContentEncrypted: text,
		Tag:              tag,
		CreatedAt:        time.Now().Unix(),
	}

	if err := m.store.SaveEpisode(ctx, ep, embedding); err != nil {
		return fmt.Errorf("failed to save episode to store: %w", err)
	}

	return nil
}

// SearchRelevantMemory embeds the query and returns the top-N most similar episodes.
func (m *MemoryManager) SearchRelevantMemory(ctx context.Context, queryText string, limit int) ([]Episode, error) {
	queryEmbedding, err := m.tei.GetEmbedding(ctx, queryText)
	if err != nil {
		return nil, fmt.Errorf("failed to get embedding for search query: %w", err)
	}

	episodes, err := m.store.GetRelevantContext(ctx, queryEmbedding, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to search relevant context: %w", err)
	}

	return episodes, nil
}
