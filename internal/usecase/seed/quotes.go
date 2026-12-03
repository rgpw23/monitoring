package seed

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"time"

	"cs2economy/internal/domain"
)

// EnsureDemoQuotes заполняет текущие и суточные котировки для предметов,
// у которых их ещё нет. Нужна при обновлении существующей demo-базы: новые
// предметы каталога появляются без истории, но страница «Рынок» должна
// сразу показывать цены и изменение за 24 часа.
func EnsureDemoQuotes(
	ctx context.Context,
	prices domain.PriceRepository,
	now time.Time,
) (int, error) {
	quotes, err := prices.Quotes(ctx, domain.ItemFilter{}, now)
	if err != nil {
		return 0, fmt.Errorf("load quotes for demo top-up: %w", err)
	}

	at := now.UTC().Truncate(time.Second)
	previousAt := at.Add(-24 * time.Hour)
	rng := rand.New(rand.NewSource(at.UnixNano()))
	snapshots := make([]domain.PriceSnapshot, 0, len(quotes)*2)
	filled := 0

	for _, quote := range quotes {
		if quote.Steam != nil && quote.CSFloat != nil {
			continue
		}
		base := BasePrice(quote.Item)
		filled++

		if quote.Steam == nil {
			current := jitterPrice(base, rng, 0.02)
			previous := jitterPrice(base, rng, 0.03)
			snapshots = append(snapshots,
				domain.PriceSnapshot{
					ItemID:     quote.Item.ID,
					Source:     domain.SourceSteam,
					PriceCents: current,
					Volume:     int64(80 + rng.Intn(6000)),
					CapturedAt: at,
				},
				domain.PriceSnapshot{
					ItemID:     quote.Item.ID,
					Source:     domain.SourceSteam,
					PriceCents: previous,
					Volume:     int64(80 + rng.Intn(6000)),
					CapturedAt: previousAt,
				},
			)
		}
		if quote.CSFloat == nil {
			_, _, ratio := categoryParams(quote.Item.Category)
			if ratio <= 0 {
				ratio = 1.2
			}
			current := jitterPrice(base/ratio, rng, 0.02)
			previous := jitterPrice(base/ratio, rng, 0.03)
			snapshots = append(snapshots,
				domain.PriceSnapshot{
					ItemID:     quote.Item.ID,
					Source:     domain.SourceCSFloat,
					PriceCents: current,
					Volume:     int64(5 + rng.Intn(400)),
					CapturedAt: at,
				},
				domain.PriceSnapshot{
					ItemID:     quote.Item.ID,
					Source:     domain.SourceCSFloat,
					PriceCents: previous,
					Volume:     int64(5 + rng.Intn(400)),
					CapturedAt: previousAt,
				},
			)
		}
	}

	if len(snapshots) == 0 {
		return 0, nil
	}
	if err := prices.SaveBatch(ctx, snapshots); err != nil {
		return 0, fmt.Errorf("save demo quotes top-up: %w", err)
	}
	return filled, nil
}

func jitterPrice(baseUSD float64, rng *rand.Rand, amplitude float64) int64 {
	if baseUSD <= 0 {
		baseUSD = 1
	}
	factor := 1 + (rng.Float64()*2-1)*amplitude
	return max(1, int64(math.Round(baseUSD*factor*100)))
}
