// Package llm implements the LLM provider interface for Gemini and OpenAI.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Message is a message in the OpenAI-compatible chat format.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Client sends requests to an OpenAI-compatible API.
type Client struct {
	apiKey     string
	baseURL    string
	modelName  string
	httpClient *http.Client
}

// NewOpenAIClient creates a client for the given OpenAI-compatible endpoint.
func NewOpenAIClient(apiKey, baseURL, modelName string) *Client {
	return &Client{
		apiKey:    apiKey,
		baseURL:   baseURL,
		modelName: modelName,
		httpClient: &http.Client{
			Timeout: 45 * time.Second,
		},
	}
}

// chatRequest mirrors the JSON body of the OpenAI Chat Completions API.
type chatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
}

// chatResponse mirrors the JSON body of the OpenAI Chat Completions API response.
type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// GenerateResponse sends the system prompt and user input to the API and returns the generated output.
func (c *Client) GenerateResponse(ctx context.Context, systemPrompt, userInput string) (string, error) {
	messages := []Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userInput},
	}

	reqBody, err := json.Marshal(chatRequest{
		Model:    c.modelName,
		Messages: messages,
	})
	if err != nil {
		return "", fmt.Errorf("failed to marshal openai request: %w", err)
	}

	url := fmt.Sprintf("%s/v1/chat/completions", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(reqBody))
	if err != nil {
		return "", fmt.Errorf("failed to create openai http request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.apiKey))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("openai api request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("openai api returned bad status: %s", resp.Status)
	}

	var result chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("failed to decode openai response: %w", err)
	}

	if len(result.Choices) == 0 {
		return "", fmt.Errorf("openai returned empty choices")
	}

	return result.Choices[0].Message.Content, nil
}
