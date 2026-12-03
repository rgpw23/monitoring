package domain

import "time"

// KeyPriceUSD — фиксированная внутриигровая цена ключа от кейса.
// Используется как якорь для индекса доступности базовых механик.
const KeyPriceUSD = 2.49

// IndexSnapshot — агрегированный срез экономических индексов.
// Хранится отдельно от котировок, чтобы графики дашборда не пересчитывались
// по миллионам строк price_snapshots.
type IndexSnapshot struct {
	ID            int64     `json:"id"`
	CapturedAt    time.Time `json:"capturedAt"`
	CPI           float64   `json:"cpi"`           // индекс потребительских цен, база 100
	SteamRate     float64   `json:"steamRate"`     // отношение Steam USD к реальному USD
	CasePriceUSD  float64   `json:"casePriceUsd"`  // цена эталонного кейса
	KeyPriceUSD   float64   `json:"keyPriceUsd"`   // фиксированная цена ключа
	Accessibility float64   `json:"accessibility"` // индекс доступности = цена кейса / цена ключа
	ItemsCount    int       `json:"itemsCount"`    // число предметов, участвовавших в расчёте
}
