// Command api serves Rowcraft's process health probe on IPv4 loopback.
package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"rowcraft/internal/httpapi"
	"rowcraft/internal/progress"
	"rowcraft/internal/studio"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var store *studio.Store
	if url, configured := os.LookupEnv("ROWCRAFT_DATABASE_URL"); configured {
		startup, cancel := context.WithTimeout(ctx, 4*time.Second)
		var err error
		store, err = studio.Open(startup, url)
		cancel()
		if err != nil {
			log.Fatal("database configuration or connection failed")
		}
		defer store.Close()
	}
	ln, err := listen(ctx)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Rowcraft API listening on http://%s", ln.Addr())
	if err := serve(ctx, ln, store); err != nil {
		log.Fatal(err)
	}
}

func listen(ctx context.Context) (net.Listener, error) {
	port, ok := os.LookupEnv("ROWCRAFT_API_PORT")
	if !ok {
		port = "8080"
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || len(port) > 5 {
		return nil, errors.New("invalid ROWCRAFT_API_PORT: expected a decimal port from 0 to 65535")
	}

	startup, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var config net.ListenConfig
	ln, err := config.Listen(startup, "tcp4", "127.0.0.1:"+strconv.Itoa(int(n)))
	if err != nil {
		return nil, errors.New("could not open API listener")
	}
	return ln, nil
}

func serve(ctx context.Context, ln net.Listener, store *studio.Store) error {
	mux := http.NewServeMux()
	if store != nil {
		var cache *progress.Cache
		if raw := os.Getenv("ROWCRAFT_REDIS_URL"); raw != "" {
			var err error
			cache, err = progress.Open(raw)
			if err != nil {
				return errors.New("invalid progress configuration")
			}
			defer cache.Close()
		}
		httpapi.RegisterWithProgress(mux, store, cache)
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte(`{"status":"ok"}`))
	})

	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(ln) }()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		// Give in-flight requests their own budget after the signal cancels ctx.
		drain, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if err := server.Shutdown(drain); err != nil {
			server.Close()
			return err
		}
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
