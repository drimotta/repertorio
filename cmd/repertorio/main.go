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
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"software.drimotta.dev/repertorio/internal/gdrive"
	"software.drimotta.dev/repertorio/internal/mailer"
	"software.drimotta.dev/repertorio/internal/sealed"
	"software.drimotta.dev/repertorio/internal/server"
	"software.drimotta.dev/repertorio/internal/store"
)

//go:embed dist/*
var embeddedWeb embed.FS

func main() {
	defaultAddr := envOrDefault("REPERTORIO_ADDR", "127.0.0.1:8080")
	defaultDB := envOrDefault("REPERTORIO_DB", "repertorio.db")
	defaultSocket := envOrDefault("REPERTORIO_SOCKET", "")

	addr := flag.String("addr", defaultAddr, "HTTP listen address (ignored when -socket is set)")
	socketPath := flag.String("socket", defaultSocket, "Unix domain socket path (e.g. /run/repertorio/repertorio.sock)")
	dbPath := flag.String("db", defaultDB, "SQLite database file path")
	seed := flag.Bool("seed", true, "Seed sample songs when the database is empty")
	flag.Parse()

	appEnv := os.Getenv("ENV")
	production := appEnv != "development" && appEnv != "test"
	baseURL := os.Getenv("REPERTORIO_BASE_URL")
	if err := server.CheckBaseURL(baseURL, production); err != nil {
		log.Fatal(err)
	}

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

	staticFS, err := fs.Sub(embeddedWeb, "dist")
	if err != nil {
		log.Fatalf("load embedded web assets: %v", err)
	}

	smtpCfg, err := mailer.LoadSMTPConfig(os.Getenv)
	if err != nil {
		log.Fatalf("load SMTP configuration: %v", err)
	}

	appSrv := server.New(st, staticFS).
		WithAuthRequired(true).
		WithSecureCookies(production).
		WithBaseURL(baseURL)
	if smtpCfg != nil {
		appSrv.WithMailer(mailer.NewSMTP(*smtpCfg))
		log.Printf("SMTP relay enabled: %s:%s (from: %s)", smtpCfg.Host, smtpCfg.Port, smtpCfg.From)
	}

	driveCfg, err := gdrive.LoadConfig(os.Getenv)
	if err != nil {
		log.Fatalf("load Google Drive configuration: %v", err)
	}
	if driveCfg != nil {
		box, err := sealed.NewBox(driveCfg.TokenKey)
		if err != nil {
			log.Fatalf("load Google Drive token key: %v", err)
		}
		appSrv.WithGoogleDrive(gdrive.New(*driveCfg), box, driveCfg.MaxUploadBytes)
		log.Printf("Google Drive uploads enabled (redirect URI: %s)", driveCfg.RedirectURL)
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           appSrv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		// Bodies have their own time limit in the server package.
		IdleTimeout: 2 * time.Minute,
	}

	// Graceful shutdown on SIGINT / SIGTERM.
	done := make(chan os.Signal, 1)
	signal.Notify(done, syscall.SIGINT, syscall.SIGTERM)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-done
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		// Separate limit, so slow requests do not use up the time for emails.
		jobsCtx, cancelJobs := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelJobs()
		if err := appSrv.WaitForBackground(jobsCtx); err != nil {
			log.Printf("stopped before all emails were sent: %v", err)
		}
	}()

	if *socketPath != "" {
		_ = os.Remove(*socketPath)
		ln, err := net.Listen("unix", *socketPath)
		if err != nil {
			log.Fatalf("listen unix socket %s: %v", *socketPath, err)
		}
		if err := os.Chmod(*socketPath, 0o660); err != nil {
			log.Fatalf("chmod unix socket %s: %v", *socketPath, err)
		}
		defer os.Remove(*socketPath)
		log.Printf("Repertório listening on unix:%s (db: %s)", *socketPath, *dbPath)
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
		<-stopped // Serve returns as soon as Shutdown begins, not when it ends.
		return
	}

	log.Printf("Repertório listening on http://%s (db: %s)", *addr, *dbPath)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
	<-stopped
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
