// Command worker dispatches durable profiling requests and executes them.
package main

import (
	"context"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"rowcraft/internal/progress"
	"rowcraft/internal/studio"
	"rowcraft/internal/worker"
)

func main() {
	debug.SetMemoryLimit(256 << 20)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	engine := os.Getenv("ROWCRAFT_DUCKDB")
	broker := os.Getenv("ROWCRAFT_AMQP_URL")
	if _, err := amqp.ParseURI(broker); err != nil {
		log.Fatal("invalid broker configuration")
	}
	version, err := exec.CommandContext(startup, engine, "-version").Output()
	if err != nil || !strings.HasPrefix(string(version), "v1.5.4 ") || broker == "" {
		log.Fatal("expected DuckDB 1.5.4 and broker configuration")
	}
	cache, err := progress.Open(os.Getenv("ROWCRAFT_REDIS_URL"))
	if err != nil {
		log.Fatal("invalid progress configuration")
	}
	defer cache.Close()
	store, err := studio.Open(startup, os.Getenv("ROWCRAFT_DATABASE_URL"))
	if err != nil {
		log.Fatal("worker database unavailable")
	}
	defer store.Close()
	cancel()
	memory := 128
	if raw := os.Getenv("ROWCRAFT_DUCKDB_MB"); raw != "" {
		memory, err = strconv.Atoi(raw)
		if err != nil || memory < 8 || memory > 128 {
			log.Fatal("expected a DuckDB budget of 8 to 128 MB")
		}
	}
	log.Print("starting profile dispatcher and two consumers")
	worker.Worker{Store: store, Cache: cache, Engine: engine, Broker: broker, Queue: "rowcraft.profile.v1", MemoryMB: memory}.Run(ctx)
}
