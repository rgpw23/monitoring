package analytics

import "cs2economy/internal/domain"

// BasketLine — один предмет корзины в момент расчёта.
type BasketLine struct {
	ItemID       int64
	Weight       float64
	SteamCents   int64
	CSFloatCents int64
}

// CPIIndex считает индекс потребительских цен по формуле Ласпейреса:
//
//	CPI = 100 · Σ(wᵢ · Pᵢ/P₀ᵢ) / Σwᵢ
//
// Базовые цены P₀ фиксируются при первом попадании предмета в корзину.
// Возвращает индекс и число предметов, реально участвовавших в расчёте.
func CPIIndex(lines []BasketLine, baselines map[int64]int64) (float64, int) {
	var weightedSum, totalWeight float64
	count := 0
	for _, line := range lines {
		if line.Weight <= 0 || line.SteamCents <= 0 {
			continue
		}
		base := baselines[line.ItemID]
		if base <= 0 {
			continue
		}
		weightedSum += line.Weight * (float64(line.SteamCents) / float64(base))
		totalWeight += line.Weight
		count++
	}
	if totalWeight <= 0 {
		return 0, 0
	}
	return weightedSum / totalWeight * 100, count
}

// SteamRate считает отношение стоимости корзины в Steam USD к её стоимости
// в реальных долларах на CSFloat. Значение > 1 означает, что цены Steam выше
// P2P-рынка, поэтому один Steam USD покупает меньше одного реального доллара.
func SteamRate(lines []BasketLine) (float64, bool) {
	var steamSum, cashSum, totalWeight float64
	for _, line := range lines {
		if line.Weight <= 0 || line.SteamCents <= 0 || line.CSFloatCents <= 0 {
			continue
		}
		steamSum += line.Weight * float64(line.SteamCents)
		cashSum += line.Weight * float64(line.CSFloatCents)
		totalWeight += line.Weight
	}
	if totalWeight <= 0 || cashSum <= 0 {
		return 0, false
	}
	return steamSum / cashSum, true
}

// InflationPct — темп инфляции/дефляции между двумя значениями индекса, %.
func InflationPct(current, previous float64) float64 {
	if previous <= 0 {
		return 0
	}
	return (current/previous - 1) * 100
}

// AccessibilityIndex — отношение цены кейса к фиксированной цене ключа.
func AccessibilityIndex(caseUSD, keyUSD float64) float64 {
	if keyUSD <= 0 {
		return 0
	}
	return caseUSD / keyUSD
}

// SpreadPct — относительная разница цен Steam и CSFloat, %.
func SpreadPct(steamCents, csfloatCents int64) (float64, bool) {
	if csfloatCents <= 0 {
		return 0, false
	}
	return float64(steamCents-csfloatCents) / float64(csfloatCents) * 100, true
}

// BasketLines преобразует котировки в строки корзины.
func BasketLines(quotes []domain.ItemQuote) []BasketLine {
	lines := make([]BasketLine, 0, len(quotes))
	for _, q := range quotes {
		line := BasketLine{ItemID: q.Item.ID, Weight: q.Item.Weight}
		if q.Steam != nil {
			line.SteamCents = q.Steam.PriceCents
		}
		if q.CSFloat != nil {
			line.CSFloatCents = q.CSFloat.PriceCents
		}
		lines = append(lines, line)
	}
	return lines
}
