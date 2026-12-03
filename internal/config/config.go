// Package config читает настройки приложения из переменных окружения.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config — полная конфигурация сервера.
type Config struct {
	HTTPAddr        string
	DatabaseURL     string
	DataSource      string // demo | live
	SteamCurrency   int
	CSFloatAPIKey   string
	ReferenceCase   string
	CollectInterval time.Duration
	CollectDelay    time.Duration
	CollectOnStart  bool
	SeedItems       bool
	DemoSeed        bool
	DemoSeedDays    int
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	ShutdownTimeout time.Duration
}

// IsDemo сообщает, используется ли демонстрационный источник данных.
func (c Config) IsDemo() bool { return c.DataSource == "demo" }

// Load читает .env (если он есть) и переменные окружения.
func Load() (Config, error) {
	loadDotEnv(".env")

	cfg := Config{
		HTTPAddr:        envString("HTTP_ADDR", ":8080"),
		DatabaseURL:     envString("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/cs2market?sslmode=disable"),
		DataSource:      strings.ToLower(envString("DATA_SOURCE", "demo")),
		SteamCurrency:   1,
		CSFloatAPIKey:   envString("CSFLOAT_API_KEY", ""),
		ReferenceCase:   envString("REFERENCE_CASE", "Fracture Case"),
		ReadTimeout:     20 * time.Second,
		WriteTimeout:    8 * time.Minute,
		ShutdownTimeout: 15 * time.Second,
	}

	var err error
	if cfg.SteamCurrency, err = envInt("STEAM_CURRENCY", cfg.SteamCurrency); err != nil {
		return Config{}, err
	}
	if cfg.DemoSeedDays, err = envInt("DEMO_SEED_DAYS", 120); err != nil {
		return Config{}, err
	}
	if cfg.CollectInterval, err = envDuration("COLLECT_INTERVAL", time.Hour); err != nil {
		return Config{}, err
	}
	defaultDelay := 1200 * time.Millisecond
	if cfg.IsDemo() {
		defaultDelay = 40 * time.Millisecond
	}
	if cfg.CollectDelay, err = envDuration("COLLECT_DELAY", defaultDelay); err != nil {
		return Config{}, err
	}
	if cfg.CollectOnStart, err = envBool("COLLECT_ON_START", false); err != nil {
		return Config{}, err
	}
	if cfg.SeedItems, err = envBool("SEED_ITEMS", true); err != nil {
		return Config{}, err
	}
	if cfg.DemoSeed, err = envBool("DEMO_SEED", true); err != nil {
		return Config{}, err
	}

	if cfg.DataSource != "demo" && cfg.DataSource != "live" {
		return Config{}, fmt.Errorf("DATA_SOURCE должен быть demo или live, получено %q", cfg.DataSource)
	}
	if cfg.CollectInterval < 10*time.Second {
		return Config{}, fmt.Errorf("COLLECT_INTERVAL должен быть не меньше 10s")
	}
	if cfg.DemoSeedDays < 1 || cfg.DemoSeedDays > 730 {
		return Config{}, fmt.Errorf("DEMO_SEED_DAYS должен быть в диапазоне 1..730")
	}
	if cfg.SteamCurrency <= 0 {
		return Config{}, fmt.Errorf("STEAM_CURRENCY должен быть положительным")
	}
	return cfg, nil
}

func envString(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: ожидается целое число, получено %q", key, raw)
	}
	return value, nil
}

func envBool(key string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s: ожидается true/false, получено %q", key, raw)
	}
	return value, nil
}

func envDuration(key string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: ожидается duration (например 15m), получено %q", key, raw)
	}
	return value, nil
}
