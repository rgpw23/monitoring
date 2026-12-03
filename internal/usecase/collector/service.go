package collector

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"cs2economy/internal/domain"
	"cs2economy/internal/usecase/analytics"
)

var (
	// ErrBusy означает, что сбор уже выполняется.
	ErrBusy = errors.New("сбор котировок уже выполняется")
	// ErrNoQuotes означает, что не удалось получить ни одной котировки.
	ErrNoQuotes = errors.New("не удалось получить ни одной котировки")
)

// Result — итог одного цикла сбора.
type Result struct {
	Items     int
	SteamOK   int
	CSFloatOK int
	Saved     int
	Index     *domain.IndexSnapshot
	Errors    []string
}

// Service — фоновый сборщик котировок (worker/collector).
type Service struct {
	items     domain.ItemRepository
	prices    domain.PriceRepository
	analytics *analytics.Service
	market    Market
	interval  time.Duration
	delay     time.Duration
	now       func() time.Time
	logger    *slog.Logger

	mu sync.Mutex
}

// NewService создаёт коллектор.
func NewService(
	items domain.ItemRepository,
	prices domain.PriceRepository,
	analyticsService *analytics.Service,
	market Market,
	interval time.Duration,
	delay time.Duration,
	logger *slog.Logger,
) *Service {
	if interval <= 0 {
		interval = time.Hour
	}
	return &Service{
		items:     items,
		prices:    prices,
		analytics: analyticsService,
		market:    market,
		interval:  interval,
		delay:     delay,
		now:       time.Now,
		logger:    logger,
	}
}

// Run запускает периодический сбор до отмены контекста.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	s.logger.Info("collector started", "interval", s.interval.String(), "delay", s.delay.String())

	for {
		select {
		case <-ctx.Done():
			s.logger.Info("collector stopped")
			return
		case <-ticker.C:
			result, err := s.CollectOnce(ctx)
			if err != nil {
				s.logger.Error("collection failed", "error", err)
				continue
			}
			s.logger.Info("collection finished",
				"items", result.Items,
				"steam_ok", result.SteamOK,
				"csfloat_ok", result.CSFloatOK,
				"saved", result.Saved,
				"errors", len(result.Errors),
			)
		}
	}
}

// CollectOnce выполняет один цикл: опрос API → пакетное сохранение → пересчёт индексов.
func (s *Service) CollectOnce(ctx context.Context) (Result, error) {
	if !s.mu.TryLock() {
		return Result{}, ErrBusy
	}
	defer s.mu.Unlock()

	items, err := s.items.List(ctx, domain.ItemFilter{})
	if err != nil {
		return Result{}, fmt.Errorf("load items: %w", err)
	}
	return s.collect(ctx, items)
}

// CollectItem обновляет котировки одного предмета. Используется сразу после
// добавления в мониторинг, чтобы пользователь не ждал фонового цикла.
func (s *Service) CollectItem(ctx context.Context, id int64) (Result, error) {
	if !s.mu.TryLock() {
		return Result{}, ErrBusy
	}
	defer s.mu.Unlock()

	item, err := s.items.Get(ctx, id)
	if err != nil {
		return Result{}, fmt.Errorf("load item: %w", err)
	}
	return s.collect(ctx, []domain.Item{item})
}

func (s *Service) collect(ctx context.Context, items []domain.Item) (Result, error) {
	if len(items) == 0 {
		return Result{}, errors.New("нет предметов для мониторинга")
	}

	// Единая метка времени на весь цикл: котировки Steam и CSFloat
	// синхронизированы, а графики спреда строятся без «дрожания».
	capturedAt := s.now().UTC().Truncate(time.Second)
	result := Result{Items: len(items)}

	lastQuotes, err := s.prices.Quotes(ctx, domain.ItemFilter{}, capturedAt.Add(-24*time.Hour))
	if err != nil {
		s.logger.Warn("cannot load previous quotes for demo market", "error", err)
	}
	lastSteam := make(map[int64]*domain.PriceSnapshot, len(lastQuotes))
	for _, quote := range lastQuotes {
		if quote.Steam != nil {
			lastSteam[quote.Item.ID] = quote.Steam
		}
	}

	snapshots := make([]domain.PriceSnapshot, 0, len(items)*2)
	for i, item := range items {
		if err := ctx.Err(); err != nil {
			result.Errors = append(result.Errors, "сбор прерван: "+err.Error())
			break
		}

		if quote, err := s.market.Steam(ctx, item, lastSteam[item.ID]); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("Steam · %s: %v", item.DisplayName, err))
			s.logger.Warn("steam quote failed", "item", item.MarketHashName, "error", err)
		} else {
			result.SteamOK++
			snapshots = append(snapshots, domain.PriceSnapshot{
				ItemID:     item.ID,
				Source:     domain.SourceSteam,
				PriceCents: quote.PriceCents,
				Volume:     quote.Volume,
				CapturedAt: capturedAt,
			})
		}

		if quote, err := s.market.CSFloat(ctx, item, lastSteam[item.ID]); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("CSFloat · %s: %v", item.DisplayName, err))
			s.logger.Warn("csfloat quote failed", "item", item.MarketHashName, "error", err)
		} else {
			result.CSFloatOK++
			snapshots = append(snapshots, domain.PriceSnapshot{
				ItemID:     item.ID,
				Source:     domain.SourceCSFloat,
				PriceCents: quote.PriceCents,
				Volume:     quote.Volume,
				CapturedAt: capturedAt,
			})
		}

		if s.delay > 0 && i < len(items)-1 {
			if err := sleepContext(ctx, s.delay); err != nil {
				break
			}
		}
	}

	if len(snapshots) == 0 {
		return result, ErrNoQuotes
	}
	if err := s.prices.SaveBatch(ctx, snapshots); err != nil {
		return result, fmt.Errorf("save quotes: %w", err)
	}
	result.Saved = len(snapshots)

	indexSnapshot, err := s.analytics.RecalculateAt(ctx, capturedAt)
	if err != nil {
		s.logger.Warn("index recalculation failed", "error", err)
	} else {
		result.Index = indexSnapshot
	}
	return result, nil
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
