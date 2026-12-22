// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package enrichment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	log "github.com/sirupsen/logrus"
)

type anthropicClientImpl struct {
	baseURL    string
	model      string
	token      string
	httpClient *http.Client
}

func newAnthropicClient(baseURL, model, token string, httpClient *http.Client) *anthropicClientImpl {
	return &anthropicClientImpl{
		baseURL:    strings.TrimRight(baseURL, "/"),
		model:      model,
		token:      token,
		httpClient: httpClient,
	}
}

type anthropicMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type anthropicReq struct {
	Model     string         `json:"model"`
	MaxTokens int            `json:"max_tokens"`
	System    string         `json:"system,omitempty"`
	Messages  []anthropicMsg `json:"messages"`
}

type anthropicContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type anthropicResp struct {
	Content    []anthropicContentBlock `json:"content"`
	StopReason string                  `json:"stop_reason"`
	Error      *anthropicAPIError      `json:"error,omitempty"`
}

type anthropicAPIError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

func (c *anthropicClientImpl) Complete(ctx context.Context, systemPrompt, userMessage string) (string, error) {
	if c.baseURL == "" {
		return "", fmt.Errorf("enrichment anthropic: AI_SAP_PROXY_URL is not configured")
	}

	if c.token == "" {
		return "", fmt.Errorf("enrichment anthropic: AI_SAP_PROXY_TOKEN is not configured")
	}

	payload := anthropicReq{
		Model:     c.model,
		MaxTokens: 4096,
		System:    systemPrompt,
		Messages:  []anthropicMsg{{Role: "user", Content: userMessage}},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("enrichment anthropic: marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/messages", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("enrichment anthropic: build request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("enrichment anthropic: http request: %w", err)
	}

	defer func() {
		if err := resp.Body.Close(); err != nil {
			log.Warnf("enrichment anthropic: error closing response body: %s", err)
		}
	}()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("enrichment anthropic: read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("enrichment anthropic: unexpected status %d: %s", resp.StatusCode, raw)
	}

	var ar anthropicResp
	if err := json.Unmarshal(raw, &ar); err != nil {
		return "", fmt.Errorf("enrichment anthropic: unmarshal response: %w", err)
	}

	if ar.Error != nil {
		return "", fmt.Errorf("enrichment anthropic: model error [%s]: %s", ar.Error.Type, ar.Error.Message)
	}

	if ar.StopReason == "max_tokens" {
		return "", fmt.Errorf("enrichment anthropic: response truncated (stop_reason=max_tokens)")
	}

	for _, block := range ar.Content {
		if block.Type == "text" {
			return strings.TrimSpace(block.Text), nil
		}
	}

	return "", fmt.Errorf("enrichment anthropic: no text content block in response")
}

type openAICompatibleClient struct {
	baseURL    string
	model      string
	token      string
	httpClient *http.Client
}

func newOpenAICompatibleClient(baseURL, model, token string, httpClient *http.Client) *openAICompatibleClient {
	return &openAICompatibleClient{
		baseURL:    strings.TrimRight(baseURL, "/"),
		model:      model,
		token:      token,
		httpClient: httpClient,
	}
}

type chatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatReq struct {
	Model     string    `json:"model"`
	MaxTokens int       `json:"max_tokens"`
	Messages  []chatMsg `json:"messages"`
}

type chatChoice struct {
	Message      chatMsg `json:"message"`
	FinishReason string  `json:"finish_reason"`
}

type chatResp struct {
	Choices []chatChoice  `json:"choices"`
	Error   *chatAPIError `json:"error,omitempty"`
}

type chatAPIError struct {
	Message string `json:"message"`
	Code    string `json:"code,omitempty"`
}

func (c *openAICompatibleClient) Complete(ctx context.Context, systemPrompt, userMessage string) (string, error) {
	if c.baseURL == "" {
		return "", fmt.Errorf("enrichment openai: AI_SAP_PROXY_URL is not configured")
	}

	if c.token == "" {
		return "", fmt.Errorf("enrichment openai: AI_SAP_PROXY_TOKEN is not configured")
	}

	payload := chatReq{
		Model:     c.model,
		MaxTokens: 4096,
		Messages: []chatMsg{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userMessage},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("enrichment openai: marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("enrichment openai: build request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("enrichment openai: http request: %w", err)
	}

	defer func() {
		if err := resp.Body.Close(); err != nil {
			log.Warnf("enrichment openai: error closing response body: %s", err)
		}
	}()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("enrichment openai: read response body: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("enrichment openai: unexpected status %d: %s", resp.StatusCode, raw)
	}

	var cr chatResp
	if err := json.Unmarshal(raw, &cr); err != nil {
		return "", fmt.Errorf("enrichment openai: unmarshal response: %w", err)
	}

	if cr.Error != nil {
		return "", fmt.Errorf("enrichment openai: model error [%s]: %s", cr.Error.Code, cr.Error.Message)
	}

	if len(cr.Choices) == 0 {
		return "", fmt.Errorf("enrichment openai: no choices in response")
	}

	if cr.Choices[0].FinishReason == "length" {
		return "", fmt.Errorf("enrichment openai: response truncated (finish_reason=length)")
	}

	return strings.TrimSpace(cr.Choices[0].Message.Content), nil
}
