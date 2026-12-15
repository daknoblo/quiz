package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/daknoblo/quiz/internal/buildinfo"
	"github.com/daknoblo/quiz/internal/quiz"
)

func main() {
	health := flag.Bool("healthcheck", false, "probe the HTTP health endpoint")
	version := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *version {
		fmt.Printf("quiz %s (%s) %s\n", buildinfo.Version, buildinfo.Channel, buildinfo.Short())
		return
	}
	if *health {
		addr := os.Getenv("QUIZ_ADDR")
		if addr == "" {
			addr = ":8080"
		}
		if addr[0] == ':' {
			addr = "127.0.0.1" + addr
		}
		client := &http.Client{Timeout: 4 * time.Second}
		resp, err := client.Get("http://" + addr + "/healthz")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != 200 {
			os.Exit(1)
		}
		return
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("quiz stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) (result error) {
	c, err := quiz.ConfigFromEnv()
	if err != nil {
		return err
	}
	store, err := quiz.OpenStore(c.DataDir)
	if err != nil {
		return err
	}
	defer func() {
		if err := store.Close(); err != nil {
			result = errors.Join(result, fmt.Errorf("close database: %w", err))
		} else {
			log.Info("database closed")
		}
	}()
	srv := &http.Server{
		Addr: c.Addr, Handler: quiz.NewServer(c, store, log).Handler(),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second,
		IdleTimeout: 75 * time.Second, MaxHeaderBytes: 16 << 10,
		// SSE and image streams set their own write deadlines, which replace this one.
		WriteTimeout: 60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	listener, err := net.Listen("tcp", c.Addr)
	if err != nil {
		return err
	}
	log.Info("quiz listening", "addr", c.Addr, "version", buildinfo.Version, "channel", buildinfo.Channel, "commit", buildinfo.Short())
	return serve(ctx, srv, listener, log)
}

func serve(ctx context.Context, srv *http.Server, listener net.Listener, log *slog.Logger) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	srv.BaseContext = func(net.Listener) context.Context { return ctx }
	handler := srv.Handler
	if handler == nil {
		handler = http.DefaultServeMux
	}
	var requests sync.WaitGroup
	var admission sync.Mutex
	stopping := false
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		admission.Lock()
		if stopping {
			admission.Unlock()
			http.Error(w, "Server is shutting down", http.StatusServiceUnavailable)
			return
		}
		requests.Add(1)
		admission.Unlock()
		defer requests.Done()
		handler.ServeHTTP(w, r)
	})
	done := make(chan error, 1)
	go func() {
		<-ctx.Done()
		admission.Lock()
		stopping = true
		admission.Unlock()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := srv.Shutdown(shutdown)
		if errors.Is(err, context.DeadlineExceeded) {
			log.Warn("HTTP shutdown deadline reached; closing active connections")
			err = srv.Close()
		} else if err != nil {
			err = errors.Join(err, srv.Close())
		}
		// Closing sockets does not wait for handlers; drain them before SQLite closes.
		requests.Wait()
		done <- err
	}()
	err := srv.Serve(listener)
	cancel()
	shutdownErr := <-done
	if !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return shutdownErr
}
