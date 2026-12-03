package analytics

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"cs2economy/internal/domain"
)

// ErrNoBasketData возвращается, когда в корзине нет предметов с ценами.
var ErrNoBasketData = errors.New("в корзине нет предметов с достаточными данными")

// Service реализует экономическую аналитику: расчёт CPI, инфляции,
// курса Steam USD и индекса доступности.
type Service struct {
	items         domain.ItemRepository
	prices        domain.PriceRepository
	indexes       domain.IndexRepository
	baselines     domain.BaselineRepository
	referenceCase string
	now           func() time.Time
	logger        *slog.Logger
}

// NewService создаёт сервис аналитики.
func NewService(
	items domain.ItemRepository,
	prices domain.PriceRepository,
	indexes domain.IndexRepository,
	baselines domain.BaselineRepository,
	referenceCase string,
	logger *slog.Logger,
) *Service {
	if referenceCase == "" {
		referenceCase = "Fracture Case"
	}
	return &Service{
		items:         items,
		prices:        prices,
		indexes:       indexes,
		baselines:     baselines,
		referenceCase: referenceCase,
		now:           time.Now,
		logger:        logger,
	}
}

// Recalculate пересчитывает и сохраняет срез индексов на текущий момент.
func (s *Service) Recalculate(ctx context.Context) (*domain.IndexSnapshot, error) {
	return s.RecalculateAt(ctx, s.now().UTC())
}

// RecalculateAt пересчитывает индексы на заданный момент времени.
// Метод идемпотентен: повторный вызов за тот же момент обновит срез.
func (s *Service) RecalculateAt(ctx context.Context, at time.Time) (*domain.IndexSnapshot, error) {
	quotes, err := s.prices.Quotes(ctx, domain.ItemFilter{OnlyBasket: true}, at.Add(-24*time.Hour))
	if err != nil {
		return nil, fmt.Errorf("load basket quotes: %w", err)
	}
	lines := BasketLines(quotes)
	if len(lines) == 0 {
		return nil, ErrNoBasketData
	}

	baselines, err := s.baselines.All(ctx)
	if err != nil {
		return nil, fmt.Errorf("load baselines: %w", err)
	}
	missing := make(map[int64]int64)
	for _, line := range lines {
		if line.SteamCents > 0 && baselines[line.ItemID] <= 0 {
			missing[line.ItemID] = line.SteamCents
		}
	}
	if len(missing) > 0 {
		if err := s.baselines.Ensure(ctx, missing, at); err != nil {
			return nil, fmt.Errorf("fix baselines: %w", err)
		}
		for id, price := range missing {
			baselines[id] = price
		}
	}

	cpi, used := CPIIndex(lines, baselines)
	if used == 0 {
		return nil, ErrNoBasketData
	}
	rate, _ := SteamRate(lines)

	casePrice := s.referenceCaseUSD(quotes)
	snapshot := domain.IndexSnapshot{
		CapturedAt:    at.UTC(),
		CPI:           cpi,
		SteamRate:     rate,
		CasePriceUSD:  casePrice,
		KeyPriceUSD:   domain.KeyPriceUSD,
		Accessibility: AccessibilityIndex(casePrice, domain.KeyPriceUSD),
		ItemsCount:    used,
	}
	if err := s.indexes.Save(ctx, snapshot); err != nil {
		return nil, fmt.Errorf("save index snapshot: %w", err)
	}
	s.logger.Info("index recalculated",
		"cpi", round(cpi, 3),
		"steam_rate", round(rate, 4),
		"case_price", casePrice,
		"accessibility", round(snapshot.Accessibility, 4),
		"items", used,
	)
	return &snapshot, nil
}

// referenceCaseUSD находит цену эталонного кейса среди котировок.
func (s *Service) referenceCaseUSD(quotes []domain.ItemQuote) float64 {
	var fallback *domain.ItemQuote
	for i := range quotes {
		q := &quotes[i]
		if q.Steam == nil {
			continue
		}
		if strings.EqualFold(q.Item.MarketHashName, s.referenceCase) {
			return q.Steam.PriceUSD()
		}
		if q.Item.Category == domain.CategoryCase {
			if fallback == nil || q.Item.Weight > fallback.Item.Weight {
				fallback = q
			}
		}
	}
	if fallback != nil && fallback.Steam != nil {
		return fallback.Steam.PriceUSD()
	}
	return 0
}

// Catalog возвращает предметы с котировками и изменением за 24 часа.
func (s *Service) Catalog(ctx context.Context, filter domain.ItemFilter) ([]domain.ItemQuote, error) {
	return s.prices.Quotes(ctx, filter, s.now().UTC().Add(-24*time.Hour))
}

// ItemDetail собирает детальную аналитику по предмету.
func (s *Service) ItemDetail(ctx context.Context, id int64) (ItemDetail, error) {
	item, err := s.items.Get(ctx, id)
	if err != nil {
		return ItemDetail{}, err
	}
	now := s.now().UTC()
	quotes, err := s.prices.Quotes(ctx, domain.ItemFilter{ID: id}, now.Add(-24*time.Hour))
	if err != nil {
		return ItemDetail{}, fmt.Errorf("load item quotes: %w", err)
	}
	var quote domain.ItemQuote
	if len(quotes) > 0 {
		quote = quotes[0]
	}
	quote.Item = item

	prev7Steam, err := s.prices.PriceAtOrBefore(ctx, id, domain.SourceSteam, now.Add(-7*24*time.Hour))
	if err != nil {
		return ItemDetail{}, err
	}
	prev30Steam, err := s.prices.PriceAtOrBefore(ctx, id, domain.SourceSteam, now.Add(-30*24*time.Hour))
	if err != nil {
		return ItemDetail{}, err
	}
	prev7Cash, err := s.prices.PriceAtOrBefore(ctx, id, domain.SourceCSFloat, now.Add(-7*24*time.Hour))
	if err != nil {
		return ItemDetail{}, err
	}
	prev30Cash, err := s.prices.PriceAtOrBefore(ctx, id, domain.SourceCSFloat, now.Add(-30*24*time.Hour))
	if err != nil {
		return ItemDetail{}, err
	}

	detail := ItemDetail{
		Item:            item,
		Steam:           quote.Steam,
		CSFloat:         quote.CSFloat,
		BasketWeightPct: item.WeightPct(),
		Changes: []Change{
			{
				Label:   "За 24 часа",
				Hours:   24,
				Steam:   percentChange(quote.Steam, quote.SteamPrev),
				CSFloat: percentChange(quote.CSFloat, quote.CSFloatPrev),
			},
			{
				Label:   "За 7 дней",
				Hours:   24 * 7,
				Steam:   percentChange(quote.Steam, prev7Steam),
				CSFloat: percentChange(quote.CSFloat, prev7Cash),
			},
			{
				Label:   "За 30 дней",
				Hours:   24 * 30,
				Steam:   percentChange(quote.Steam, prev30Steam),
				CSFloat: percentChange(quote.CSFloat, prev30Cash),
			},
		},
	}
	if spread, ok := quote.SpreadPct(); ok {
		detail.Spread = &spread
	}

	baselines, err := s.baselines.All(ctx)
	if err == nil {
		if base, ok := baselines[id]; ok && base > 0 {
			detail.BaselineCents = &base
		}
	}

	history, err := s.prices.History(ctx, id, now.Add(-30*24*time.Hour))
	if err != nil {
		return ItemDetail{}, fmt.Errorf("load item history: %w", err)
	}
	rows := BuildHistoryRows(history)
	if len(rows) > 12 {
		rows = rows[len(rows)-12:]
	}
	// Показываем свежие срезы сверху.
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	detail.Recent = rows

	return detail, nil
}

// ItemSeries возвращает ряды цен и спреда для графика предмета.
func (s *Service) ItemSeries(ctx context.Context, id int64, days int) (ItemSeries, error) {
	if days <= 0 {
		days = 30
	}
	if days > 365 {
		days = 365
	}
	if _, err := s.items.Get(ctx, id); err != nil {
		return ItemSeries{}, err
	}
	history, err := s.prices.History(ctx, id, s.now().UTC().Add(-time.Duration(days)*24*time.Hour))
	if err != nil {
		return ItemSeries{}, fmt.Errorf("load item history: %w", err)
	}
	rows := BuildHistoryRows(history)
	rows = downsampleRows(rows, 200)

	series := ItemSeries{
		ItemID:  id,
		Days:    days,
		Period:  fmt.Sprintf("%dd", days),
		Steam:   make([]ItemPoint, 0, len(rows)),
		CSFloat: make([]ItemPoint, 0, len(rows)),
		Spread:  make([]ItemPoint, 0, len(rows)),
	}
	for _, row := range rows {
		if row.SteamCents > 0 {
			series.Steam = append(series.Steam, ItemPoint{T: row.CapturedAt, V: float64(row.SteamCents) / 100})
		}
		if row.CSFloatCents > 0 {
			series.CSFloat = append(series.CSFloat, ItemPoint{T: row.CapturedAt, V: float64(row.CSFloatCents) / 100})
		}
		if row.Spread != nil {
			series.Spread = append(series.Spread, ItemPoint{T: row.CapturedAt, V: *row.Spread})
		}
	}
	return series, nil
}

// BuildHistoryRows синхронизирует котировки двух площадок по времени.
func BuildHistoryRows(snapshots []domain.PriceSnapshot) []HistoryRow {
	byTime := make(map[int64]*HistoryRow, len(snapshots))
	order := make([]int64, 0, len(snapshots))
	for _, s := range snapshots {
		key := s.CapturedAt.UnixNano()
		row, ok := byTime[key]
		if !ok {
			row = &HistoryRow{CapturedAt: s.CapturedAt}
			byTime[key] = row
			order = append(order, key)
		}
		switch s.Source {
		case domain.SourceSteam:
			row.SteamCents = s.PriceCents
		case domain.SourceCSFloat:
			row.CSFloatCents = s.PriceCents
		}
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })

	rows := make([]HistoryRow, 0, len(order))
	for _, key := range order {
		row := *byTime[key]
		if row.SteamCents > 0 && row.CSFloatCents > 0 {
			spread, _ := SpreadPct(row.SteamCents, row.CSFloatCents)
			row.Spread = &spread
		}
		rows = append(rows, row)
	}
	return rows
}

func downsampleRows(rows []HistoryRow, maxPoints int) []HistoryRow {
	if len(rows) <= maxPoints || maxPoints <= 0 {
		return rows
	}
	stride := (len(rows) + maxPoints - 1) / maxPoints
	result := make([]HistoryRow, 0, maxPoints)
	for i := 0; i < len(rows); i += stride {
		result = append(result, rows[i])
	}
	if last := rows[len(rows)-1]; result[len(result)-1].CapturedAt != last.CapturedAt {
		result = append(result, last)
	}
	return result
}

func percentChange(current, previous *domain.PriceSnapshot) *float64 {
	if current == nil || previous == nil || previous.PriceCents <= 0 {
		return nil
	}
	value := float64(current.PriceCents-previous.PriceCents) / float64(previous.PriceCents) * 100
	return &value
}

func round(v float64, digits int) float64 {
	factor := 1.0
	for i := 0; i < digits; i++ {
		factor *= 10
	}
	return float64(int64(v*factor+0.5)) / factor
}
