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

	"kolegyum/internal/config"
	"kolegyum/internal/db"
	"kolegyum/internal/engine"
	"kolegyum/internal/httpapi"
	"kolegyum/internal/mcp"
	"kolegyum/internal/secret"
	"kolegyum/internal/tools"
	"kolegyum/internal/webpage"
)

func main() {
	if err := run(); err != nil {
		slog.Error("sunucu durdu", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	box, err := secret.New(cfg.EncryptionKey)
	if err != nil {
		return err
	}
	if !box.Ready() {
		slog.Warn("ENCRYPTION_KEY tanımlı değil; token'lı sağlayıcı kaydedilemez")
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := httpapi.Seed(ctx, pool); err != nil {
		return err
	}
	hub := engine.NewHub()
	servers := mcp.New(pool, box, webpage.NewClient(cfg.AllowPrivatePages))
	pages := webpage.New(cfg.AllowPrivatePages)
	kit := tools.New(pages, cfg.JinaURL)
	eng := engine.New(pool, box, pages, kit, servers, hub)
	engineDone := make(chan struct{})
	go func() {
		defer close(engineDone)
		eng.Run(ctx)
	}()

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           httpapi.New(httpapi.Deps{DB: pool, Pool: pool, Box: box, Engine: eng, Tools: kit, MCP: servers, Hub: hub, Closing: ctx.Done()}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	slog.Info("sunucu hazır", "port", cfg.Port)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	// Yeni dağıtımda süren isteklerin bitmesi beklenir.
	shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	// Motor durmadan havuz kapanmamalı; süren münazaralar yeni sunucuda devam eder.
	select {
	case <-engineDone:
	case <-shutdown.Done():
	}
	return nil
}
