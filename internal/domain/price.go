package domain

import "time"

// Source — торговая площадка, с которой получена котировка.
type Source string

const (
	SourceSteam   Source = "steam"
	SourceCSFloat Source = "csfloat"
)

// Label возвращает название площадки для интерфейса.
func (s Source) Label() string {
	switch s {
	case SourceSteam:
		return "Steam Market"
	case SourceCSFloat:
		return "CSFloat"
	default:
		return string(s)
	}
}

// PriceSnapshot — сохранённый срез цены предмета на конкретной площадке.
// Все цены хранятся в центах, чтобы избежать ошибок округления float.
type PriceSnapshot struct {
	ID         int64
	ItemID     int64
	Source     Source
	PriceCents int64
	Volume     int64
	CapturedAt time.Time
}

// PriceUSD переводит цену в доллары.
func (p PriceSnapshot) PriceUSD() float64 { return float64(p.PriceCents) / 100 }

// PriceQuote — «сырая» котировка, полученная от внешнего API.
type PriceQuote struct {
	PriceCents int64
	Volume     int64
}

// ItemQuote объединяет предмет и его актуальные котировки с обеих площадок.
// Previous-поля содержат цену на момент сравнения (например, 24 часа назад).
type ItemQuote struct {
	Item        Item
	Steam       *PriceSnapshot
	CSFloat     *PriceSnapshot
	SteamPrev   *PriceSnapshot
	CSFloatPrev *PriceSnapshot
}

// SpreadPct — разница между ценой Steam и CSFloat в процентах.
// Положительное значение означает, что в Steam предмет дороже.
func (q ItemQuote) SpreadPct() (float64, bool) {
	if q.Steam == nil || q.CSFloat == nil || q.CSFloat.PriceCents <= 0 {
		return 0, false
	}
	return float64(q.Steam.PriceCents-q.CSFloat.PriceCents) / float64(q.CSFloat.PriceCents) * 100, true
}

// SteamChangePct — изменение цены Steam относительно предыдущего среза.
func (q ItemQuote) SteamChangePct() (float64, bool) {
	if q.Steam == nil || q.SteamPrev == nil || q.SteamPrev.PriceCents <= 0 {
		return 0, false
	}
	return changePct(q.Steam.PriceCents, q.SteamPrev.PriceCents), true
}

// CSFloatChangePct — изменение цены CSFloat относительно предыдущего среза.
func (q ItemQuote) CSFloatChangePct() (float64, bool) {
	if q.CSFloat == nil || q.CSFloatPrev == nil || q.CSFloatPrev.PriceCents <= 0 {
		return 0, false
	}
	return changePct(q.CSFloat.PriceCents, q.CSFloatPrev.PriceCents), true
}

func changePct(current, previous int64) float64 {
	return (float64(current) - float64(previous)) / float64(previous) * 100
}
