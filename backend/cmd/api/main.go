package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"pdfAiParserV1/internal/config"
	"pdfAiParserV1/internal/handler"
	"pdfAiParserV1/internal/openrouter"
	"pdfAiParserV1/internal/service"
)

func main() {
	logger := log.New(os.Stdout, "", log.Ldate|log.Ltime)
	if err := run(logger); err != nil {
		logger.Fatal(err)
	}
}

func run(logger *log.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	client := openrouter.NewClient(cfg, logger)
	svc := service.New(client)
	api := handler.New(svc, cfg.MaxUploadBytes, cfg.Timeout, logger)
	server := newServer(cfg, api)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger.Printf("Forma: http://%s | OpenRouter model=%s | PDF parser=%s", cfg.Address, cfg.Model, cfg.PDFEngine)
	logger.Printf("AI timeout=%s", cfg.Timeout)
	logger.Print("PDF отправляется только по кнопке «Распознать с ИИ». Расход токенов будет виден после ответа OpenRouter.")
	return serve(ctx, server, 30*time.Second, logger)
}

func newServer(cfg config.Config, api *handler.Handler) *http.Server {
	const uploadTimeout = 60 * time.Second
	return &http.Server{
		Addr:              cfg.Address,
		Handler:           newRouter(cfg.FrontendDir, api.Parse),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       uploadTimeout,
		// The write deadline starts at the headers, before PDF upload and AI processing.
		WriteTimeout:   cfg.Timeout + uploadTimeout + 30*time.Second,
		IdleTimeout:    60 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}
}

// serverLifecycle allows shutdown orchestration to be tested without opening ports.
type serverLifecycle interface {
	ListenAndServe() error
	Shutdown(context.Context) error
	Close() error
}

func serve(ctx context.Context, server serverLifecycle, timeout time.Duration, logger *log.Logger) error {
	serverErrors := make(chan error, 1)
	go func() { serverErrors <- server.ListenAndServe() }()
	select {
	case err := <-serverErrors:
		return serverError(err)
	case <-ctx.Done():
	}
	logger.Print("Остановка сервера: ожидаем завершения текущих запросов...")
	// The shutdown deadline must not inherit the already canceled signal context.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Print("Время завершения истекло или shutdown завершился ошибкой: закрываем соединения")
		closeErr := server.Close()
		if closeErr != nil {
			closeErr = fmt.Errorf("close HTTP server: %w", closeErr)
		}
		return errors.Join(fmt.Errorf("shutdown HTTP server: %w", err), closeErr, serverError(<-serverErrors))
	}
	if err := serverError(<-serverErrors); err != nil {
		return err
	}
	logger.Print("Сервер остановлен")
	return nil
}

func serverError(err error) error {
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("serve HTTP: %w", err)
	}
	return nil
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
