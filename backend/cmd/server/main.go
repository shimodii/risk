// Command server runs the Territory Conquest backend.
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

	"territory-conquest/internal/api"
	"territory-conquest/internal/auth"
	"territory-conquest/internal/config"
	"territory-conquest/internal/database"
	"territory-conquest/internal/game"
	"territory-conquest/internal/lobby"
	"territory-conquest/internal/realtime"
	"territory-conquest/internal/repository"
	"territory-conquest/migrations"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

// healthcheck is used by the container HEALTHCHECK (the runtime image has no curl).
func healthcheck() int {
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = ":8000"
	}
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1" + addr + "/api/health")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	level := slog.LevelInfo
	_ = level.UnmarshalText([]byte(cfg.LogLevel))
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.DatabaseURL, cfg.DBWaitTimeout, log)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Migrate(ctx, pool, migrations.FS, log); err != nil {
		return err
	}

	worldMap, err := game.LoadDefaultMap()
	if err != nil {
		return err
	}
	store := repository.New(pool)
	engine := game.NewEngine(worldMap)
	sessions := &auth.Sessions{Store: store, TTL: cfg.SessionTTL, Secure: cfg.CookieSecure}
	lob := &lobby.Service{Store: store, Engine: engine, Log: log}
	hub := realtime.NewHub(log, store, lob, engine, sessions, realtime.Options{
		ReconnectGrace: cfg.ReconnectGrace,
		MaxMessage:     cfg.WSMaxMessage,
		AllowedOrigins: cfg.AllowedOrigins,
	})
	srv := &api.Server{Log: log, Store: store, Sessions: sessions, Lobby: lob, Hub: hub, Map: worldMap, TrustProxy: cfg.TrustProxy}

	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Info("server listening", "addr", cfg.ListenAddr, "env", cfg.Env, "reconnect_grace", cfg.ReconnectGrace.String())
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	hub.Close()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		return err
	}
	log.Info("shutdown complete")
	return nil
}
