package openrouter

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"pdfAiParserV1/internal/config"
	"pdfAiParserV1/internal/model"
	"pdfAiParserV1/prompts"
)

type Client struct {
	HTTP                              *http.Client
	APIKey, BaseURL, Model, PDFEngine string
	Logger                            *log.Logger
}

func NewClient(cfg config.Config, logger *log.Logger) *Client {
	return &Client{
		HTTP: &http.Client{
			Timeout:       cfg.Timeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
		},
		APIKey:    cfg.APIKey,
		BaseURL:   cfg.BaseURL,
		Model:     cfg.Model,
		PDFEngine: cfg.PDFEngine,
		Logger:    logger,
	}
}

func (c *Client) chatRequest(pdf []byte) ChatRequest {
	return ChatRequest{
		Model:          c.Model,
		Stream:         false,
		Temperature:    0,
		MaxTokens:      2048,
		ResponseFormat: ResponseFormat{Type: "json_object"},
		Messages: []ChatMessage{
			{Role: "system", Content: []ContentPart{{Type: "text", Text: prompts.Invoice}}},
			{Role: "user", Content: []ContentPart{
				{Type: "text", Text: "Extract the proforma header fields as JSON."},
				{Type: "file", File: &FileContent{
					Filename: "proforma.pdf",
					FileData: "data:application/pdf;base64," + base64.StdEncoding.EncodeToString(pdf),
				}},
			}},
		},
		Plugins: []Plugin{{ID: "file-parser", PDF: PDFOptions{Engine: c.PDFEngine}}},
	}
}

func (c *Client) Extract(ctx context.Context, pdf []byte) (string, *model.Usage, error) {
	payload := c.chatRequest(pdf)
	body, err := json.Marshal(payload)
	if err != nil {
		return "", nil, fmt.Errorf("marshal OpenRouter request: %w", err)
	}
	started := time.Now()
	c.Logger.Printf("OpenRouter: начало запроса; PDF=%d байт; HTTP timeout=%s", len(pdf), c.HTTP.Timeout)
	ctx = c.tracedContext(ctx, started)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", nil, fmt.Errorf("create OpenRouter request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		c.logRequestError(err, started)
		return "", nil, fmt.Errorf("send OpenRouter request: %w", err)
	}
	c.Logger.Printf("OpenRouter: заголовки ответа получены; HTTP=%d; длительность=%s", resp.StatusCode, time.Since(started).Round(time.Millisecond))
	defer func() {
		if err := resp.Body.Close(); err != nil {
			c.Logger.Print("OpenRouter: не удалось закрыть тело ответа")
		}
	}()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024+1))
	if err != nil {
		c.logRequestError(err, started)
		return "", nil, fmt.Errorf("read OpenRouter response: %w", err)
	}
	if len(data) > 2*1024*1024 {
		c.Logger.Print("OpenRouter: токены недоступны; ответ не прочитан")
		return "", nil, errors.New("OpenRouter response exceeds 2 MiB limit")
	}
	var result ChatResponse
	decodeErr := json.Unmarshal(data, &result)
	// Log usage before validating content: rejected/truncated answers can still incur tokens.
	if result.Usage != nil {
		c.Logger.Printf("OpenRouter: входные токены=%d; выходные токены=%d; всего токенов=%d; HTTP=%d; длительность=%s", result.Usage.PromptTokens, result.Usage.CompletionTokens, result.Usage.TotalTokens, resp.StatusCode, time.Since(started).Round(time.Millisecond))
	} else {
		c.Logger.Printf("OpenRouter: токены недоступны (usage не получен); HTTP=%d; длительность=%s", resp.StatusCode, time.Since(started).Round(time.Millisecond))
	}
	if resp.StatusCode != http.StatusOK {
		return "", result.Usage, c.httpError(resp.StatusCode, result.Error)
	}
	if decodeErr != nil {
		return "", result.Usage, fmt.Errorf("decode OpenRouter response: %w", decodeErr)
	}
	if result.Error != nil || len(result.Choices) == 0 {
		return "", result.Usage, fmt.Errorf("OpenRouter вернул некорректный ответ")
	}
	if result.Choices[0].FinishReason != "stop" {
		return "", result.Usage, fmt.Errorf("AI не завершил распознавание; ответ отклонён, чтобы не подставлять неполные данные")
	}
	return result.Choices[0].Message.Content, result.Usage, nil
}
