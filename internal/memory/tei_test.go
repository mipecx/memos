package memory

import (
	"context"
	"os"
	"testing"
)

// TestTeiClient_GetEmbedding_Integration verifies the integration between
// the TeiClient and a running TEI (Text Embeddings Inference) service.
//
// It performs a live request to the specified endpoint to ensure that the
// client can successfully retrieve an embedding vector for a given input string.
func TestTeiClient_GetEmbedding_Integration(t *testing.T) {
	teiURL := os.Getenv("TEI_URL")
	if os.Getenv("MEMOS_INTEGRATION") == "" || teiURL == "" {
		t.Skip("set MEMOS_INTEGRATION=1 and TEI_URL to run against a text-embeddings-inference server")
	}
	client := NewTeiClient(teiURL)
	ctx := context.Background()

	text := "Testing vector generation for our memory system"

	embedding, err := client.GetEmbedding(ctx, text)
	if err != nil {
		t.Fatalf("Failed to get embedding from TEI: %v", err)
	}

	expectedDimension := 384
	if len(embedding) != expectedDimension {
		t.Errorf("Expected embedding dimension %d, got %d", expectedDimension, len(embedding))
	}

	t.Logf("Success! Vector received. First 3 coordinates: %v", embedding[:3])
}
