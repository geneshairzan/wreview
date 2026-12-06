package main

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"wreview/internal/wr"
)

func main() {
	cfg := wr.LoadConfig()
	if len(os.Args) > 1 && os.Args[1] == "sentra-setup" {
		if err := wr.SentraSetup(cfg); err != nil {
			log.Fatal(err)
		}
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if u, err := url.Parse(cfg.AppURL); err != nil || (u.Scheme != "https" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1") {
		log.Printf("warning: APP_URL %q is not https; session cookies will not be marked Secure", cfg.AppURL)
	}
	if cfg.SentraURL == "" && !cfg.DevLogin {
		log.Printf("warning: SENTRA_URL is not set; nobody can sign in")
	}

	pool, err := wr.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err := wr.Migrate(ctx, pool, cfg.MigrationsDir); err != nil {
		log.Fatal(err)
	}

	app := wr.New(cfg, pool)
	go app.Janitor(ctx)
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: app, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 120 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	log.Printf("wreview listening on :%s (%s)", cfg.Port, cfg.AppURL)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
