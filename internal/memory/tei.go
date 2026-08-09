// Package memory talks to the text-embeddings-inference (TEI) service.
package memory

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// TeiClient generates embeddings via the TEI service.
type TeiClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewTeiClient creates a client for the given TEI base URL.
func NewTeiClient(baseURL string) *TeiClient {
	return &TeiClient{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// teiRequest is the payload sent to the TEI service.
type teiRequest struct {
	Inputs string `json:"inputs"`
}

// GetEmbedding sends text to the TEI service and returns the embedding vector.
func (c *TeiClient) GetEmbedding(ctx context.Context, text string) ([]float32, error) {
	reqBody, err := json.Marshal(teiRequest{Inputs: text})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal tei request: %w", err)
	}

	url := fmt.Sprintf("%s/embed", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create http request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tei request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tei returned bad status: %s", resp.Status)
	}

	var result [][]float32
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode tei response: %w", err)
	}

	if len(result) == 0 || len(result[0]) == 0 {
		return nil, fmt.Errorf("tei returned empty embedding")
	}

	return result[0], nil
}
