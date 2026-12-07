package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestShutdownWaitsForInflightRequests(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered, release := make(chan struct{}), make(chan struct{})
	handlerDone := make(chan struct{})
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-r.Context().Done()
		<-release
		_, _ = io.WriteString(w, "persisted")
		close(handlerDone)
	})}
	done := make(chan error, 1)
	go func() { done <- serve(ctx, server, listener, slog.New(slog.NewTextHandler(io.Discard, nil))) }()
	response := make(chan error, 1)
	go func() {
		client := &http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://" + listener.Addr().String())
		if err == nil {
			_, err = io.ReadAll(resp.Body)
			_ = resp.Body.Close()
		}
		response <- err
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("request did not enter handler")
	}
	cancel()
	select {
	case err := <-done:
		close(release)
		t.Fatalf("server returned before in-flight work completed: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown did not cancel request context and drain handler")
	}
	select {
	case <-handlerDone:
	default:
		t.Fatal("handler outlived server shutdown")
	}
	if err := <-response; err != nil {
		t.Fatal(err)
	}
}

func TestShutdownClosesStalledConnectionBeforeDrainingHandler(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered, interrupted, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	defer close(release)
	handlerDone := make(chan struct{})
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(entered)
		_, _ = io.Copy(io.Discard, r.Body)
		close(interrupted)
		<-release
		close(handlerDone)
	})}
	done := make(chan error, 1)
	go func() { done <- serve(ctx, server, listener, slog.New(slog.NewTextHandler(io.Discard, nil))) }()
	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := io.WriteString(conn, "POST / HTTP/1.1\r\nHost: localhost\r\nContent-Length: 8\r\n\r\nx"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("request did not enter handler")
	}
	start := time.Now()
	cancel()
	select {
	case <-interrupted:
	case <-time.After(7 * time.Second):
		t.Fatal("shutdown did not interrupt the stalled connection within seven seconds")
	}
	select {
	case err := <-done:
		t.Fatalf("server returned before interrupted handler completed: %v", err)
	default:
	}
	release <- struct{}{}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown did not drain interrupted handler")
	}
	if elapsed := time.Since(start); elapsed >= 8*time.Second {
		t.Fatalf("shutdown took %s, want less than eight seconds", elapsed)
	}
	select {
	case <-handlerDone:
	default:
		t.Fatal("handler outlived server shutdown")
	}
}
