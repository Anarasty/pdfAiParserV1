package openrouter

import (
	"encoding/json"
	"fmt"

	"pdfAiParserV1/internal/model"
)

// ChatRequest is the Chat Completions payload sent to OpenRouter.
type ChatRequest struct {
	Model          string         `json:"model"`
	Stream         bool           `json:"stream"`
	Temperature    float64        `json:"temperature"`
	MaxTokens      int            `json:"max_tokens"`
	ResponseFormat ResponseFormat `json:"response_format"`
	Messages       []ChatMessage  `json:"messages"`
	Plugins        []Plugin       `json:"plugins"`
}

type ResponseFormat struct {
	Type string `json:"type"`
}

type ChatMessage struct {
	Role    string        `json:"role"`
	Content []ContentPart `json:"content"`
}

type ContentPart struct {
	Type string       `json:"type"`
	Text string       `json:"text,omitempty"`
	File *FileContent `json:"file,omitempty"`
}

type FileContent struct {
	Filename string `json:"filename"`
	FileData string `json:"file_data"`
}

type Plugin struct {
	ID  string     `json:"id"`
	PDF PDFOptions `json:"pdf"`
}

type PDFOptions struct {
	Engine string `json:"engine"`
}

type ChatResponse struct {
	ID      string       `json:"id"`
	Usage   *model.Usage `json:"usage"`
	Choices []Choice     `json:"choices"`
	Error   *APIError    `json:"error"`
}

type Choice struct {
	FinishReason string          `json:"finish_reason"`
	Message      ResponseMessage `json:"message"`
}

type ResponseMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Code can be a number or a string depending on the provider.
type APIError struct {
	Code     json.RawMessage `json:"code,omitempty"`
	Message  string          `json:"message"`
	Metadata *ErrorMetadata  `json:"metadata,omitempty"`
}

type ErrorMetadata struct {
	LimitSource string `json:"limit_source"`
}

// HTTPError keeps the public message separate from redacted upstream diagnostics.
type HTTPError struct {
	StatusCode      int
	Message         string
	ProviderMessage string
	LimitSource     string
}

func (e *HTTPError) Error() string {
	message := e.PublicMessage()
	if e.ProviderMessage != "" {
		return fmt.Sprintf("%s; upstream=%q; limit_source=%q", message, e.ProviderMessage, e.LimitSource)
	}
	return message
}

func (e *HTTPError) PublicMessage() string {
	return fmt.Sprintf("%s (HTTP %d)", e.Message, e.StatusCode)
}
