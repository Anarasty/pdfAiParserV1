package openrouter_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptrace"
	"strings"
	"testing"
	"time"

	"pdfAiParserV1/internal/config"
	"pdfAiParserV1/internal/openrouter"
	"pdfAiParserV1/internal/service"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

func TestExtractionPreservesCauses(t *testing.T) {
	sourceErr := errors.New("source failure")
	for _, name := range []string{"transport", "read body", "decode response"} {
		t.Run(name, func(t *testing.T) {
			client := openrouter.NewClient(config.Config{BaseURL: "https://example.test", Model: "test", Timeout: time.Second}, log.New(io.Discard, "", 0))
			client.HTTP.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
				if name == "transport" {
					return nil, sourceErr
				}
				var body io.Reader = strings.NewReader("{")
				if name == "read body" {
					body = failingReader{err: sourceErr}
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(body)}, nil
			})
			_, err := service.New(client).Parse(context.Background(), []byte("%PDF-1.7"))
			if name == "decode response" {
				var syntaxErr *json.SyntaxError
				if !errors.As(err, &syntaxErr) {
					t.Fatalf("lost JSON error: %v", err)
				}
			} else if !errors.Is(err, sourceErr) {
				t.Fatalf("lost source error: %v", err)
			}
		})
	}
}

func TestRequestDeadlineAndStageLogs(t *testing.T) {
	var logs bytes.Buffer
	client := openrouter.NewClient(config.Config{BaseURL: "https://example.test", Timeout: time.Second}, log.New(&logs, "", 0))
	client.HTTP.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		trace := httptrace.ContextClientTrace(r.Context())
		if trace == nil {
			t.Fatal("request has no diagnostic trace")
		}
		trace.GotConn(httptrace.GotConnInfo{})
		trace.WroteRequest(httptrace.WroteRequestInfo{})
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	_, _, err := client.Extract(ctx, []byte("%PDF-1.7"))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline cause was lost: %v", err)
	}
	for _, stage := range []string{"начало запроса", "соединение получено", "запрос передан в соединение", "истёк лимит ожидания ответа"} {
		if !strings.Contains(logs.String(), stage) {
			t.Fatalf("missing stage %q: %s", stage, logs.String())
		}
	}
}
