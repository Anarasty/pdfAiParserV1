package handler

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type failedResponseWriter struct {
	header   http.Header
	statuses []int
	writes   int
}

func (w *failedResponseWriter) Header() http.Header    { return w.header }
func (w *failedResponseWriter) WriteHeader(status int) { w.statuses = append(w.statuses, status) }
func (w *failedResponseWriter) Write([]byte) (int, error) {
	w.writes++
	return 0, io.ErrClosedPipe
}

func TestJSONResponseWriteFailureIsLogged(t *testing.T) {
	var logs bytes.Buffer
	h := New(nil, 1024, 0, log.New(&logs, "", 0))
	writer := &failedResponseWriter{header: make(http.Header)}
	// An invalid upload exercises the actual public error response path.
	h.Parse(writer, httptest.NewRequest(http.MethodPost, "/api/parse", nil))
	if len(writer.statuses) != 1 || writer.statuses[0] != http.StatusBadRequest {
		t.Fatalf("unexpected response status writes: %v", writer.statuses)
	}
	if writer.writes != 1 {
		t.Fatalf("response retried after headers were sent: %d writes", writer.writes)
	}
	if !strings.Contains(logs.String(), "encode JSON response") || !strings.Contains(logs.String(), io.ErrClosedPipe.Error()) {
		t.Fatalf("missing response write error: %s", logs.String())
	}
}

func TestJSONEncodingFailureIsLogged(t *testing.T) {
	var logs bytes.Buffer
	h := New(nil, 1024, 0, log.New(&logs, "", 0))
	recorder := httptest.NewRecorder()
	h.writeJSON(recorder, http.StatusOK, make(chan int))
	if !strings.Contains(logs.String(), "json: unsupported type") {
		t.Fatalf("encoding error was lost: %s", logs.String())
	}
}
