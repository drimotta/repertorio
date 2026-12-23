// SPDX-License-Identifier: AGPL-3.0-or-later

// Command repertorio runs the Repertório HTTP server backed by SQLite with
// embedded web assets.
package main

import (
	"context"
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"software.drimotta.dev/repertorio/internal/server"
	"software.drimotta.dev/repertorio/internal/store"
)

//go:embed web/*
var embeddedWeb embed.FS

func main() {
	defaultAddr := envOrDefault("REPERTORIO_ADDR", "127.0.0.1:8080")
	defaultDB := envOrDefault("REPERTORIO_DB", "repertorio.db")

	addr := flag.String("addr", defaultAddr, "HTTP listen address")
	dbPath := flag.String("db", defaultDB, "SQLite database file path")
	seed := flag.Bool("seed", true, "Seed sample songs when the database is empty")
	flag.Parse()

	st, err := store.OpenSQLite(*dbPath)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer st.Close()

	if *seed {
		if err := st.SeedIfEmpty(context.Background()); err != nil {
			log.Fatalf("seed database: %v", err)
		}
	}

	staticFS, err := fs.Sub(embeddedWeb, "web")
	if err != nil {
		log.Fatalf("load embedded web assets: %v", err)
	}

	appEnv := os.Getenv("ENV")
	secureCookies := appEnv != "development" && appEnv != "test"

	srv := &http.Server{
		Addr: *addr,
		Handler: server.New(st, staticFS).
			WithAuthRequired(true).
			WithSecureCookies(secureCookies).
			Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	// Graceful shutdown on SIGINT / SIGTERM.
	done := make(chan os.Signal, 1)
	signal.Notify(done, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-done
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()

	log.Printf("Repertório listening on http://%s (db: %s)", *addr, *dbPath)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
