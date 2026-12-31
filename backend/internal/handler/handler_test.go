package handler_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pdfAiParserV1/internal/handler"
	"pdfAiParserV1/internal/model"
	"pdfAiParserV1/internal/openrouter"
	"pdfAiParserV1/internal/service"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestParsePipeline(t *testing.T) {
	valid := `{"proforma_country":"IT","company_country":"UA","document_number":"PI-001","currency":"EUR","total_amount":"638.00"}`
	cases := []struct {
		name, content, finish, pdf string
		upstream, status           int
		usage, timeout             bool
	}{
		{"success", valid, "stop", "%PDF-1.7 test", 200, 200, true, false},
		{"null values", `{"proforma_country":null,"company_country":null,"document_number":null,"currency":null,"total_amount":null}`, "stop", "%PDF-1.7", 200, 200, true, false},
		{"malformed JSON", "not json", "stop", "%PDF-1.7", 200, 502, true, false},
		{"wrong types", `{"proforma_country":42,"company_country":null,"document_number":null,"currency":null,"total_amount":null}`, "stop", "%PDF-1.7", 200, 502, true, false},
		{"missing keys", `{}`, "stop", "%PDF-1.7", 200, 502, true, false},
		{"truncated", valid, "length", "%PDF-1.7", 200, 502, true, false},
		{"upstream billing error", "", "", "%PDF-1.7", 402, 502, false, false},
		{"usage absent", valid, "stop", "%PDF-1.7", 200, 200, false, false},
		{"timeout", "", "", "%PDF-1.7", 0, 504, false, true},
		{"not PDF", valid, "stop", "not pdf", 200, 415, false, false},
		{"oversized", valid, "stop", "%PDF-" + strings.Repeat("x", 1024), 200, 413, false, false},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := log.New(&logs, "", 0)
			calls := 0
			transport := transportFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Path != "/api/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test-secret" {
					t.Fatal("wrong endpoint or authorization")
				}
				var payload struct {
					Model          string `json:"model"`
					ResponseFormat struct {
						Type string `json:"type"`
					} `json:"response_format"`
					Plugins []struct {
						ID  string `json:"id"`
						PDF struct {
							Engine string `json:"engine"`
						} `json:"pdf"`
					} `json:"plugins"`
					Messages []struct {
						Content json.RawMessage `json:"content"`
					} `json:"messages"`
				}
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Fatal(err)
				}
				if payload.Model != "deepseek/test" || payload.ResponseFormat.Type != "json_object" || len(payload.Plugins) != 1 || payload.Plugins[0].PDF.Engine != "cloudflare-ai" {
					t.Fatal("wrong model, JSON mode, or parser")
				}
				var parts []struct {
					Type string `json:"type"`
					File struct {
						Data string `json:"file_data"`
					} `json:"file"`
				}
				if len(payload.Messages) != 2 {
					t.Fatal("missing prompt")
				}
				if err := json.Unmarshal(payload.Messages[1].Content, &parts); err != nil {
					t.Fatal(err)
				}
				if len(parts) != 2 || parts[1].Type != "file" || parts[1].File.Data != "data:application/pdf;base64,"+base64.StdEncoding.EncodeToString([]byte(tt.pdf)) {
					t.Fatal("incorrect PDF payload")
				}
				if tt.timeout {
					return nil, context.DeadlineExceeded
				}
				response := map[string]any{"choices": []any{map[string]any{"finish_reason": tt.finish, "message": map[string]string{"content": tt.content}}}}
				if tt.usage {
					response["usage"] = map[string]int{"prompt_tokens": 100, "completion_tokens": 25, "total_tokens": 125}
				}
				if tt.upstream != 200 {
					response["error"] = map[string]string{"message": "private provider details"}
				}
				data, _ := json.Marshal(response)
				return &http.Response{StatusCode: tt.upstream, Body: io.NopCloser(bytes.NewReader(data)), Header: make(http.Header)}, nil
			})
			client := &openrouter.Client{HTTP: &http.Client{Transport: transport}, APIKey: "test-secret", BaseURL: "https://example.test/api/v1", Model: "deepseek/test", PDFEngine: "cloudflare-ai", Logger: logger}
			h := handler.Handler{Service: &service.Service{Extractor: client}, MaxUploadBytes: 1024, Timeout: time.Second, Logger: logger}
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			part, err := writer.CreateFormFile("file", "test.pdf")
			if err != nil {
				t.Fatal(err)
			}
			_, _ = part.Write([]byte(tt.pdf))
			_ = writer.Close()
			req := httptest.NewRequest(http.MethodPost, "/api/parse", &body)
			req.Header.Set("Content-Type", writer.FormDataContentType())
			recorder := httptest.NewRecorder()
			h.Parse(recorder, req)
			if recorder.Code != tt.status {
				t.Fatalf("status=%d expected=%d body=%s", recorder.Code, tt.status, recorder.Body.String())
			}
			if tt.status == 415 || tt.status == 413 {
				if calls != 0 {
					t.Fatal("invalid upload reached AI")
				}
				return
			}
			if calls != 1 {
				t.Fatalf("AI calls=%d", calls)
			}
			if strings.Contains(logs.String(), "test-secret") || strings.Contains(recorder.Body.String(), "private provider details") {
				t.Fatal("sensitive data leaked")
			}
			if tt.usage && !strings.Contains(logs.String(), "всего токенов=125") {
				t.Fatal("missing usage log")
			}
			if !tt.usage && !strings.Contains(logs.String(), "токены недоступны") {
				t.Fatal("missing unavailable usage log")
			}
			if tt.status == 200 {
				var result model.Result
				if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if tt.name == "null values" && len(result.Warnings) != 5 {
					t.Fatal("missing warnings")
				}
				if tt.name == "success" && (result.Invoice.TotalAmount == nil || *result.Invoice.TotalAmount != "638.00") {
					t.Fatal("incorrect extraction")
				}
			}
		})
	}
}
