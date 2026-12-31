package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/reapier/go-stash-vr/internal/appconfig"
	"github.com/reapier/go-stash-vr/internal/stash"
	"github.com/reapier/go-stash-vr/internal/store"
	"github.com/reapier/go-stash-vr/internal/web"
)

var version = "dev"

func main() {
	cfg := appconfig.Load()

	for _, name := range []string{"CACHE_DIR", "HSP_DIR", "FILES_REFACTOR"} {
		if v, ok := os.LookupEnv(name); ok && v != "" {
			slog.Warn("ignoring obsolete environment variable", "name", name)
		}
	}
	if cfg.APIKey == "" {
		slog.Warn("API_KEY is not set; authentication is disabled and Stash is assumed unauthenticated")
	}

	client := stash.NewClient(cfg.APIURL, cfg.APIKey, cfg.DisableCertVerification)
	st := store.New(client, cfg.APIKey, cfg.RefreshInterval())

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go st.Run(ctx)

	handler := web.NewServer(st, cfg.APIKey, cfg.APIURL, cfg.SessionSecret).Handler()
	srv := &http.Server{
		Addr:              ":5000",
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("go-stash-vr listening", "version", version, "addr", srv.Addr, "stash", cfg.APIURL, "refresh_minutes", cfg.RefreshMinutes)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("http server failed", "err", err)
			os.Exit(1)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
