package main

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"testing"
	"time"
)

type testServer struct {
	listen   func() error
	shutdown func(context.Context) error
	close    func() error
}

func (s testServer) ListenAndServe() error              { return s.listen() }
func (s testServer) Shutdown(ctx context.Context) error { return s.shutdown(ctx) }
func (s testServer) Close() error                       { return s.close() }

func TestServeWaitsForActiveRequests(t *testing.T) {
	started := make(chan struct{})
	listenerClosed := make(chan struct{})
	shutdownStarted := make(chan context.Context, 1)
	requestsFinished := make(chan struct{})
	forcedClose := make(chan struct{}, 1)
	server := testServer{
		listen: func() error {
			close(started)
			<-listenerClosed
			return http.ErrServerClosed
		},
		shutdown: func(ctx context.Context) error {
			close(listenerClosed)
			shutdownStarted <- ctx
			select {
			case <-requestsFinished:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
		close: func() error { forcedClose <- struct{}{}; return nil },
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- serve(ctx, server, time.Second, log.New(io.Discard, "", 0)) }()
	<-started
	cancel()
	shutdownCtx := <-shutdownStarted
	if shutdownCtx.Err() != nil {
		t.Fatal("shutdown inherited canceled signal context")
	}
	if _, ok := shutdownCtx.Deadline(); !ok {
		t.Fatal("shutdown has no deadline")
	}
	select {
	case err := <-finished:
		t.Fatalf("server exited before requests completed: %v", err)
	default:
	}
	close(requestsFinished)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	select {
	case <-forcedClose:
		t.Fatal("graceful shutdown forced connections closed")
	default:
	}
}

func TestServeForcesCloseAfterDeadline(t *testing.T) {
	started := make(chan struct{})
	listenerClosed := make(chan struct{})
	closeCalled := false
	closeError := errors.New("close failure")
	server := testServer{
		listen: func() error { close(started); <-listenerClosed; return http.ErrServerClosed },
		shutdown: func(ctx context.Context) error {
			close(listenerClosed)
			<-ctx.Done()
			return ctx.Err()
		},
		close: func() error { closeCalled = true; return closeError },
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- serve(ctx, server, time.Millisecond, log.New(io.Discard, "", 0)) }()
	<-started
	cancel()
	err := <-finished
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, closeError) {
		t.Fatalf("shutdown/close errors were lost: %v", err)
	}
	if !closeCalled {
		t.Fatal("expired shutdown did not close connections")
	}
}

func TestServeReturnsStartupError(t *testing.T) {
	startupError := errors.New("listen failure")
	server := testServer{
		listen:   func() error { return startupError },
		shutdown: func(context.Context) error { t.Fatal("shutdown called after startup failure"); return nil },
		close:    func() error { t.Fatal("close called after startup failure"); return nil },
	}
	err := serve(context.Background(), server, time.Second, log.New(io.Discard, "", 0))
	if !errors.Is(err, startupError) {
		t.Fatalf("startup error was lost: %v", err)
	}
}
