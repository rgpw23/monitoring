package analytics

import (
	"context"
	"sort"
	"time"

	"cs2economy/internal/domain"
)

// Dashboard собирает все метрики и ряды для главной страницы.
func (s *Service) Dashboard(ctx context.Context) (Dashboard, error) {
	now := s.now().UTC()
	dashboard := Dashboard{
		KeyPrice:   domain.KeyPriceUSD,
		Categories: make([]CategoryWeight, 0, len(domain.AllCategories)),
		Gainers:    []Mover{},
		Losers:     []Mover{},
		Series:     Series{H24: []ChartPoint{}, D7: []ChartPoint{}, D30: []ChartPoint{}},
	}

	items, err := s.items.List(ctx, domain.ItemFilter{})
	if err != nil {
		return dashboard, err
	}
	dashboard.Counts.Items = len(items)

	weights := make(map[domain.Category]*CategoryWeight, len(domain.AllCategories))
	for _, item := range items {
		if !item.InBasket {
			continue
		}
		dashboard.Counts.Basket++
		entry, ok := weights[item.Category]
		if !ok {
			entry = &CategoryWeight{Category: item.Category, Label: item.Category.Label()}
			weights[item.Category] = entry
		}
		entry.Items++
		entry.Weight += item.Weight
	}
	for _, category := range domain.AllCategories {
		if entry, ok := weights[category]; ok {
			dashboard.Categories = append(dashboard.Categories, *entry)
		}
	}

	latest, err := s.indexes.Latest(ctx)
	if err != nil {
		return dashboard, err
	}
	if latest == nil {
		return dashboard, nil
	}
	dashboard.HasData = true
	dashboard.Latest = latest
	dashboard.LastUpdated = latest.CapturedAt

	periods := []struct {
		offset time.Duration
		target **float64
	}{
		{24 * time.Hour, &dashboard.Inflation.H24},
		{7 * 24 * time.Hour, &dashboard.Inflation.D7},
		{30 * 24 * time.Hour, &dashboard.Inflation.D30},
	}
	for _, period := range periods {
		previous, err := s.indexes.AtOrBefore(ctx, now.Add(-period.offset))
		if err != nil {
			return dashboard, err
		}
		if previous == nil || previous.CPI <= 0 || previous.CapturedAt.Equal(latest.CapturedAt) {
			continue
		}
		value := InflationPct(latest.CPI, previous.CPI)
		*period.target = &value
	}

	snapshots, err := s.indexes.ListSince(ctx, now.Add(-30*24*time.Hour))
	if err != nil {
		return dashboard, err
	}
	dashboard.Series = buildSeries(snapshots, now)

	quotes, err := s.prices.Quotes(ctx, domain.ItemFilter{}, now.Add(-24*time.Hour))
	if err != nil {
		return dashboard, err
	}
	dashboard.Gainers, dashboard.Losers = topMovers(quotes, 5)

	return dashboard, nil
}

// topMovers выбирает лидеров роста и падения среди предметов с данными за 24 часа.
func topMovers(quotes []domain.ItemQuote, limit int) ([]Mover, []Mover) {
	candidates := make([]Mover, 0, len(quotes))
	for _, quote := range quotes {
		change, ok := quote.SteamChangePct()
		if !ok || quote.Steam == nil {
			continue
		}
		candidates = append(candidates, Mover{
			Item:       quote.Item,
			PriceCents: quote.Steam.PriceCents,
			ChangePct:  change,
		})
	}

	gainers := make([]Mover, len(candidates))
	copy(gainers, candidates)
	sort.Slice(gainers, func(i, j int) bool { return gainers[i].ChangePct > gainers[j].ChangePct })
	gainers = filterMovers(gainers, limit, func(v float64) bool { return v > 0 })

	losers := make([]Mover, len(candidates))
	copy(losers, candidates)
	sort.Slice(losers, func(i, j int) bool { return losers[i].ChangePct < losers[j].ChangePct })
	losers = filterMovers(losers, limit, func(v float64) bool { return v < 0 })

	return gainers, losers
}

func filterMovers(movers []Mover, limit int, keep func(float64) bool) []Mover {
	result := make([]Mover, 0, limit)
	for _, mover := range movers {
		if !keep(mover.ChangePct) {
			continue
		}
		result = append(result, mover)
		if len(result) == limit {
			break
		}
	}
	return result
}

func buildSeries(snapshots []domain.IndexSnapshot, now time.Time) Series {
	return Series{
		H24: downsample(snapshots, now.Add(-24*time.Hour), time.Hour),
		D7:  downsample(snapshots, now.Add(-7*24*time.Hour), 6*time.Hour),
		D30: downsample(snapshots, now.Add(-30*24*time.Hour), 24*time.Hour),
	}
}

func downsample(snapshots []domain.IndexSnapshot, since time.Time, bucket time.Duration) []ChartPoint {
	points := make([]ChartPoint, 0, 128)
	var lastBucket time.Time
	for _, snapshot := range snapshots {
		if snapshot.CapturedAt.Before(since) {
			continue
		}
		key := snapshot.CapturedAt.Truncate(bucket)
		point := ChartPoint{
			T:             snapshot.CapturedAt,
			CPI:           snapshot.CPI,
			SteamRate:     snapshot.SteamRate,
			Accessibility: snapshot.Accessibility,
		}
		if len(points) > 0 && key.Equal(lastBucket) {
			points[len(points)-1] = point
			continue
		}
		points = append(points, point)
		lastBucket = key
	}
	if len(points) == 0 && len(snapshots) > 0 {
		latest := snapshots[len(snapshots)-1]
		points = append(points, ChartPoint{
			T:             latest.CapturedAt,
			CPI:           latest.CPI,
			SteamRate:     latest.SteamRate,
			Accessibility: latest.Accessibility,
		})
	}
	return points
}
