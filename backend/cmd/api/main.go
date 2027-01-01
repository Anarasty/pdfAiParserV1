package main

import (
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"pdfAiParserV1/internal/config"
	"pdfAiParserV1/internal/handler"
	"pdfAiParserV1/internal/openrouter"
	"pdfAiParserV1/internal/service"
)

func main() {
	logger := log.New(os.Stdout, "", log.Ldate|log.Ltime)
	cfg, err := config.Load()
	if err != nil {
		logger.Fatal(err)
	}
	client := &openrouter.Client{HTTP: &http.Client{Timeout: cfg.Timeout, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}, APIKey: cfg.APIKey, BaseURL: cfg.BaseURL, Model: cfg.Model, PDFEngine: cfg.PDFEngine, Logger: logger}
	api := &handler.Handler{Service: &service.Service{Extractor: client}, MaxUploadBytes: cfg.MaxUploadBytes, Timeout: cfg.Timeout, Logger: logger}
	mux := newRouter(cfg.FrontendDir, api.Parse)
	server := &http.Server{Addr: cfg.Address, Handler: mux, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: cfg.Timeout + 30*time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 20}
	logger.Printf("Forma: http://%s | OpenRouter model=%s | PDF parser=%s", cfg.Address, cfg.Model, cfg.PDFEngine)
	logger.Print("PDF отправляется только по кнопке «Распознать с ИИ». Расход токенов будет виден после ответа OpenRouter.")
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Fatal(err)
	}
}

func newRouter(frontendDir string, parse http.HandlerFunc) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/parse", parse)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "API route not found", http.StatusNotFound)
	})
	files := http.FileServer(http.Dir(frontendDir))
	// Keep both catch-all paths methodless to avoid ambiguous ServeMux patterns.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		files.ServeHTTP(w, r)
	})
	return mux
}
