package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cs2economy/internal/config"
	httpdelivery "cs2economy/internal/delivery/http"
	"cs2economy/internal/repository/postgres"
	"cs2economy/internal/usecase/analytics"
	"cs2economy/internal/usecase/collector"
	"cs2economy/internal/usecase/item"
	"cs2economy/internal/usecase/seed"
	"cs2economy/web"
)

func main() {
	if err := run(); err != nil {
		slog.Error("application failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)
	logger.Info("starting CS2 Market Pulse",
		"addr", cfg.HTTPAddr,
		"data_source", cfg.DataSource,
		"collect_interval", cfg.CollectInterval.String(),
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := openDatabase(ctx, cfg.DatabaseURL, logger)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := postgres.Migrate(ctx, db, logger); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}

	itemRepo := postgres.NewItemRepository(db)
	priceRepo := postgres.NewPriceRepository(db)
	indexRepo := postgres.NewIndexRepository(db)
	baselineRepo := postgres.NewBaselineRepository(db)

	itemService := item.NewService(itemRepo)
	analyticsService := analytics.NewService(itemRepo, priceRepo, indexRepo, baselineRepo, cfg.ReferenceCase, logger)

	if cfg.SeedItems {
		items, created, err := seed.EnsureItems(ctx, itemRepo)
		if err != nil {
			return fmt.Errorf("seed items: %w", err)
		}
		if created > 0 {
			logger.Info("default items created", "count", created, "total", len(items))
		}

		if cfg.IsDemo() && cfg.DemoSeed {
			priceCount, err := priceRepo.Count(ctx)
			if err != nil {
				return fmt.Errorf("count prices: %w", err)
			}
			if priceCount == 0 {
				logger.Info("generating demo price history", "days", cfg.DemoSeedDays)
				if err := seed.GenerateHistory(ctx, items, priceRepo, baselineRepo, indexRepo, time.Now(), cfg.DemoSeedDays); err != nil {
					return fmt.Errorf("generate demo history: %w", err)
				}
				logger.Info("demo history generated")
			} else {
				// В существующей базе могли появиться новые предметы каталога.
				// Даём им правдоподобные текущие и суточные котировки.
				filled, err := seed.EnsureDemoQuotes(ctx, priceRepo, time.Now())
				if err != nil {
					return fmt.Errorf("top up demo quotes: %w", err)
				}
				if filled > 0 {
					logger.Info("demo quotes topped up", "items", filled)
				}
			}
		}
	}

	market := buildMarket(cfg)
	collectorService := collector.NewService(
		itemRepo, priceRepo, analyticsService, market,
		cfg.CollectInterval, cfg.CollectDelay, logger,
	)

	if cfg.CollectOnStart {
		go func() {
			result, err := collectorService.CollectOnce(ctx)
			if err != nil {
				logger.Warn("initial collection failed", "error", err)
				return
			}
			logger.Info("initial collection finished", "saved", result.Saved, "errors", len(result.Errors))
		}()
	}
	go collectorService.Run(ctx)

	renderer, err := httpdelivery.NewRenderer(web.FS)
	if err != nil {
		return fmt.Errorf("init renderer: %w", err)
	}
	staticFS, err := fs.Sub(web.FS, "static")
	if err != nil {
		return fmt.Errorf("init static files: %w", err)
	}

	handler := httpdelivery.NewHandler(renderer, itemService, analyticsService, collectorService, db, logger)
	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler.Routes(staticFS),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("http server started", "addr", cfg.HTTPAddr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	case err := <-serverErr:
		return fmt.Errorf("http server: %w", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown server: %w", err)
	}
	logger.Info("server stopped")
	return nil
}

func buildMarket(cfg config.Config) collector.Market {
	if cfg.IsDemo() {
		return collector.NewDemoMarket()
	}
	steam := collector.NewSteamClient("", cfg.SteamCurrency)
	csfloat := collector.NewCSFloatClient("", cfg.CSFloatAPIKey)
	return collector.NewLiveMarket(steam, csfloat)
}

func openDatabase(ctx context.Context, dsn string, logger *slog.Logger) (*sql.DB, error) {
	const attempts = 15
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		db, err := postgres.Open(ctx, dsn)
		if err == nil {
			return db, nil
		}
		lastErr = err
		delay := time.Duration(attempt) * time.Second
		if delay > 5*time.Second {
			delay = 5 * time.Second
		}
		logger.Warn("database is not ready", "attempt", attempt, "error", err, "retry_in", delay.String())

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
	}
	return nil, fmt.Errorf("database is unavailable after %d attempts: %w", attempts, lastErr)
}
