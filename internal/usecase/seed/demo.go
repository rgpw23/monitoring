package seed

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"time"

	"cs2economy/internal/domain"
	"cs2economy/internal/usecase/analytics"
)

// GenerateHistory создаёт правдоподобную историю котировок и индексов.
// Используется только в demo-режиме: реальные API не нагружаются, а
// интерфейс получает наполненные графики сразу после первого запуска.
func GenerateHistory(
	ctx context.Context,
	items []domain.Item,
	prices domain.PriceRepository,
	baselines domain.BaselineRepository,
	indexes domain.IndexRepository,
	now time.Time,
	days int,
) error {
	if len(items) == 0 {
		return nil
	}
	if days <= 0 {
		days = 120
	}

	end := now.UTC().Truncate(time.Second)
	start := end.Add(-time.Duration(days) * 24 * time.Hour).Truncate(6 * time.Hour)
	if !start.Before(end) {
		start = end.Add(-time.Hour)
	}

	const step = 6 * time.Hour
	timestamps := make([]time.Time, 0, days*4+2)
	for t := start; t.Before(end); t = t.Add(step) {
		timestamps = append(timestamps, t)
	}
	timestamps = append(timestamps, end)

	rng := rand.New(rand.NewSource(20260517))
	paths := make([]*demoPath, 0, len(items))
	for _, item := range items {
		drift, volatility, ratio := categoryParams(item.Category)
		path := &demoPath{
			Item:         item,
			Base:         BasePrice(item),
			DriftPerStep: drift / 4,
			Volatility:   volatility,
			Phase:        rng.Float64() * 2 * math.Pi,
			Ratio:        ratio,
			Steam:        make([]int64, len(timestamps)),
			CSFloat:      make([]int64, len(timestamps)),
		}
		for i, t := range timestamps {
			path.Deviation = path.Deviation*0.97 + rng.NormFloat64()*path.Volatility
			seasonal := 0.015 * math.Sin(
				2*math.Pi*float64(t.Sub(start))/float64(45*24*time.Hour)+path.Phase,
			)
			multiplier := math.Exp(path.DriftPerStep*float64(i) + path.Deviation + seasonal)
			path.Steam[i] = max(1, int64(math.Round(path.Base*multiplier*100)))
		}
		for i := range timestamps {
			ratio := path.Ratio * (1 + rng.NormFloat64()*0.004)
			if ratio < 1.02 {
				ratio = 1.02
			}
			path.CSFloat[i] = max(1, int64(math.Round(float64(path.Steam[i])/ratio)))
		}
		paths = append(paths, path)
	}

	baselinePrices := make(map[int64]int64, len(paths))
	for _, path := range paths {
		if path.Item.InBasket {
			baselinePrices[path.Item.ID] = path.Steam[0]
		}
	}
	if err := baselines.Ensure(ctx, baselinePrices, start); err != nil {
		return fmt.Errorf("seed baselines: %w", err)
	}

	snapshots := make([]domain.PriceSnapshot, 0, len(paths)*len(timestamps)*2)
	for i, at := range timestamps {
		for _, path := range paths {
			snapshots = append(snapshots,
				domain.PriceSnapshot{
					ItemID:     path.Item.ID,
					Source:     domain.SourceSteam,
					PriceCents: path.Steam[i],
					Volume:     int64(80 + rng.Intn(6000)),
					CapturedAt: at,
				},
				domain.PriceSnapshot{
					ItemID:     path.Item.ID,
					Source:     domain.SourceCSFloat,
					PriceCents: path.CSFloat[i],
					Volume:     int64(5 + rng.Intn(400)),
					CapturedAt: at,
				},
			)
		}
	}
	if err := prices.SaveBatch(ctx, snapshots); err != nil {
		return fmt.Errorf("seed price history: %w", err)
	}

	reference := referencePath(paths)
	indexSnapshots := make([]domain.IndexSnapshot, 0, len(timestamps))
	for i, at := range timestamps {
		lines := make([]analytics.BasketLine, 0, len(paths))
		for _, path := range paths {
			if !path.Item.InBasket {
				continue
			}
			lines = append(lines, analytics.BasketLine{
				ItemID:       path.Item.ID,
				Weight:       path.Item.Weight,
				SteamCents:   path.Steam[i],
				CSFloatCents: path.CSFloat[i],
			})
		}
		cpi, used := analytics.CPIIndex(lines, baselinePrices)
		if used == 0 {
			continue
		}
		rate, _ := analytics.SteamRate(lines)
		casePrice := 0.0
		if reference != nil {
			casePrice = float64(reference.Steam[i]) / 100
		}
		indexSnapshots = append(indexSnapshots, domain.IndexSnapshot{
			CapturedAt:    at,
			CPI:           cpi,
			SteamRate:     rate,
			CasePriceUSD:  casePrice,
			KeyPriceUSD:   domain.KeyPriceUSD,
			Accessibility: analytics.AccessibilityIndex(casePrice, domain.KeyPriceUSD),
			ItemsCount:    used,
		})
	}
	if err := indexes.SaveBatch(ctx, indexSnapshots); err != nil {
		return fmt.Errorf("seed index history: %w", err)
	}
	return nil
}

type demoPath struct {
	Item         domain.Item
	Base         float64
	DriftPerStep float64
	Volatility   float64
	Deviation    float64
	Phase        float64
	Ratio        float64
	Steam        []int64
	CSFloat      []int64
}

func categoryParams(category domain.Category) (dailyDrift, volatility, cashRatio float64) {
	switch category {
	case domain.CategoryCase:
		return 0.0016, 0.0050, 1.18
	case domain.CategoryCapsule:
		return 0.0012, 0.0060, 1.22
	case domain.CategoryKnife:
		return 0.0004, 0.0025, 1.38
	default:
		return 0.0007, 0.0035, 1.16
	}
}

func referencePath(paths []*demoPath) *demoPath {
	var fallback *demoPath
	for _, path := range paths {
		if path.Item.MarketHashName == "Fracture Case" {
			return path
		}
		if path.Item.Category == domain.CategoryCase {
			if fallback == nil || path.Item.Weight > fallback.Item.Weight {
				fallback = path
			}
		}
	}
	return fallback
}
