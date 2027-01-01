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

	"pdfAiParserV1/internal/model"
	"pdfAiParserV1/prompts"
)

type Client struct {
	HTTP                              *http.Client
	APIKey, BaseURL, Model, PDFEngine string
	Logger                            *log.Logger
}

type response struct {
	ID      string       `json:"id"`
	Usage   *model.Usage `json:"usage"`
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error json.RawMessage `json:"error"`
}

func (c *Client) Extract(ctx context.Context, pdf []byte) (string, *model.Usage, error) {
	payload := map[string]any{
		"model": c.Model, "stream": false, "temperature": 0, "max_tokens": 2048,
		"response_format": map[string]string{"type": "json_object"},
		"messages": []any{
			map[string]any{"role": "system", "content": prompts.Invoice},
			map[string]any{"role": "user", "content": []any{
				map[string]string{"type": "text", "text": "Extract the proforma header fields as JSON."},
				map[string]any{"type": "file", "file": map[string]string{"filename": "proforma.pdf", "file_data": "data:application/pdf;base64," + base64.StdEncoding.EncodeToString(pdf)}},
			}},
		},
		"plugins": []any{map[string]any{"id": "file-parser", "pdf": map[string]string{"engine": c.PDFEngine}}},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", nil, fmt.Errorf("не удалось сформировать AI-запрос")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", nil, fmt.Errorf("не удалось сформировать AI-запрос")
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")
	started := time.Now()
	resp, err := c.HTTP.Do(req)
	if err != nil {
		c.Logger.Printf("OpenRouter: токены недоступны; длительность=%s; ошибка соединения/таймаут", time.Since(started).Round(time.Millisecond))
		if ctx.Err() != nil {
			return "", nil, ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return "", nil, context.DeadlineExceeded
		}
		return "", nil, fmt.Errorf("OpenRouter недоступен или превышено время ожидания")
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			c.Logger.Print("OpenRouter: не удалось закрыть тело ответа")
		}
	}()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024+1))
	if err != nil || len(data) > 2*1024*1024 {
		c.Logger.Print("OpenRouter: токены недоступны; ответ не прочитан")
		return "", nil, fmt.Errorf("не удалось прочитать ответ OpenRouter")
	}
	var result response
	decodeErr := json.Unmarshal(data, &result)
	// Log usage before validating content: rejected/truncated answers can still incur tokens.
	if result.Usage != nil {
		c.Logger.Printf("OpenRouter: входные токены=%d; выходные токены=%d; всего токенов=%d; HTTP=%d; длительность=%s", result.Usage.PromptTokens, result.Usage.CompletionTokens, result.Usage.TotalTokens, resp.StatusCode, time.Since(started).Round(time.Millisecond))
	} else {
		c.Logger.Printf("OpenRouter: токены недоступны (usage не получен); HTTP=%d; длительность=%s", resp.StatusCode, time.Since(started).Round(time.Millisecond))
	}
	if resp.StatusCode != http.StatusOK {
		message := "ошибка OpenRouter, попробуйте позже"
		switch resp.StatusCode {
		case 401, 403:
			message = "OpenRouter отклонил доступ: проверьте API-ключ и права"
		case 402:
			message = "недостаточно средств на балансе OpenRouter"
		case 429:
			message = "лимит запросов OpenRouter, попробуйте позже"
		case 400, 404, 422:
			message = "OpenRouter отклонил запрос: проверьте модель и поддержку PDF/JSON"
		}
		return "", result.Usage, fmt.Errorf("%s (HTTP %d)", message, resp.StatusCode)
	}
	if decodeErr != nil || len(result.Error) > 0 && string(result.Error) != "null" || len(result.Choices) == 0 {
		return "", result.Usage, fmt.Errorf("OpenRouter вернул некорректный ответ")
	}
	if result.Choices[0].FinishReason != "stop" {
		return "", result.Usage, fmt.Errorf("AI не завершил распознавание; ответ отклонён, чтобы не подставлять неполные данные")
	}
	return result.Choices[0].Message.Content, result.Usage, nil
}
