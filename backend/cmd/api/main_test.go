package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestRouter(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("frontend"), 0600); err != nil {
		t.Fatal(err)
	}
	// Construction itself must not panic on conflicting patterns.
	parseCalls := 0
	mux := newRouter(dir, func(w http.ResponseWriter, r *http.Request) {
		parseCalls++
		w.WriteHeader(http.StatusAccepted)
	})
	for _, test := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/", 200},
		{"HEAD", "/", 200},
		{"POST", "/", 405},
		{"POST", "/api/parse", 202},
		{"GET", "/api/parse", 404},
		{"GET", "/api/missing", 404},
		{"POST", "/api/missing", 404},
	} {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			mux.ServeHTTP(recorder, httptest.NewRequest(test.method, test.path, nil))
			if recorder.Code != test.status {
				t.Fatalf("status=%d, expected=%d", recorder.Code, test.status)
			}
			if test.method == "GET" && test.path == "/" && recorder.Body.String() != "frontend" {
				t.Fatal("frontend was not served")
			}
		})
	}
	if parseCalls != 1 {
		t.Fatalf("parse calls=%d, expected=1", parseCalls)
	}
}
