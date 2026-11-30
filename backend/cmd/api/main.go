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

	"github.com/redis/go-redis/v9"

	"github.com/tatrancong028-sudo/casino/internal/abac"
	"github.com/tatrancong028-sudo/casino/internal/config"
	"github.com/tatrancong028-sudo/casino/internal/game"
	"github.com/tatrancong028-sudo/casino/internal/game/baccarat"
	"github.com/tatrancong028-sudo/casino/internal/game/slot"
	"github.com/tatrancong028-sudo/casino/internal/game/taixiu"
	"github.com/tatrancong028-sudo/casino/internal/game/xocdia"
	httpapi "github.com/tatrancong028-sudo/casino/internal/http"
	"github.com/tatrancong028-sudo/casino/internal/store"
	"github.com/tatrancong028-sudo/casino/internal/wallet"
	"github.com/tatrancong028-sudo/casino/internal/ws"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cfg); err != nil {
		slog.Error("exit", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, cfg config.Config) error {
	if err := store.RunMigrations(cfg.DatabaseURL); err != nil {
		return err
	}
	st, err := store.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer st.Close()

	rdb := connectRedis(ctx, cfg.RedisURL)
	if rdb != nil {
		defer rdb.Close()
	}

	if err := st.BootstrapABAC(ctx,
		cfg.AdminBootstrapUsername, cfg.AdminBootstrapPassword,
		cfg.AdminSupportUsername, cfg.AdminSupportPassword,
		cfg.AdminFinanceUsername, cfg.AdminFinancePassword,
	); err != nil {
		return err
	}
	policies, err := st.ListPolicies(ctx)
	if err != nil {
		return err
	}
	access := abac.NewEngine()
	if len(policies) > 0 {
		access.Set(policies)
	}

	wallets := wallet.New(st)
	hub := ws.NewHub(rdb)
	modules := map[string]game.Module{
		"taixiu":   taixiu.New(),
		"baccarat": baccarat.New(),
		"xocdia":   xocdia.New(),
	}
	engine := game.NewEngine(st, wallets, hub, modules)
	if err := engine.Start(ctx); err != nil {
		return err
	}

	srv := &httpapi.Server{
		Cfg:    cfg,
		Store:  st,
		Wallet: wallets,
		Engine: engine,
		ABAC:   access,
		Slot:   &slot.Service{Store: st, Wallet: wallets},
		Hub:    hub,
	}
	srv.WS = ws.NewHandler(hub, st, engine, cfg.JWTSecret, cfg.CORSOrigin)

	httpSrv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("listen", "addr", cfg.HTTPAddr)
		err := httpSrv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		return err
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	return <-errCh
}

func connectRedis(ctx context.Context, url string) *redis.Client {
	if url == "" {
		return nil
	}
	opt, err := redis.ParseURL(url)
	if err != nil {
		slog.Warn("redis url", "err", err)
		return nil
	}
	rdb := redis.NewClient(opt)
	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		slog.Warn("redis unavailable; presence disabled, rooms still run on postgres", "err", err)
		_ = rdb.Close()
		return nil
	}
	slog.Info("redis connected")
	return rdb
}
