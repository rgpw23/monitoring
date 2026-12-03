package analytics

import (
	"time"

	"cs2economy/internal/domain"
)

// Inflation хранит темп инфляции за периоды. nil означает «недостаточно данных».
type Inflation struct {
	H24 *float64 `json:"24h,omitempty"`
	D7  *float64 `json:"7d,omitempty"`
	D30 *float64 `json:"30d,omitempty"`
}

// Counts — количество отслеживаемых предметов и предметов корзины.
type Counts struct {
	Items  int `json:"items"`
	Basket int `json:"basket"`
}

// ChartPoint — точка ряда для Chart.js.
type ChartPoint struct {
	T             time.Time `json:"t"`
	CPI           float64   `json:"cpi"`
	SteamRate     float64   `json:"rate"`
	Accessibility float64   `json:"accessibility"`
}

// Series содержит ряды индексов за три периода.
type Series struct {
	H24 []ChartPoint `json:"24h"`
	D7  []ChartPoint `json:"7d"`
	D30 []ChartPoint `json:"30d"`
}

// CategoryWeight — агрегированный вес категории в корзине.
type CategoryWeight struct {
	Category domain.Category `json:"category"`
	Label    string          `json:"label"`
	Items    int             `json:"items"`
	Weight   float64         `json:"weight"`
}

// Mover — предмет-лидер по изменению цены.
type Mover struct {
	Item       domain.Item `json:"item"`
	PriceCents int64       `json:"priceCents"`
	ChangePct  float64     `json:"changePct"`
}

// Dashboard — данные главной страницы и JSON API.
type Dashboard struct {
	HasData     bool                  `json:"hasData"`
	Latest      *domain.IndexSnapshot `json:"latest,omitempty"`
	LastUpdated time.Time             `json:"lastUpdated,omitempty"`
	Inflation   Inflation             `json:"inflation"`
	Counts      Counts                `json:"counts"`
	Series      Series                `json:"series"`
	Categories  []CategoryWeight      `json:"categoryWeights"`
	Gainers     []Mover               `json:"gainers"`
	Losers      []Mover               `json:"losers"`
	KeyPrice    float64               `json:"keyPriceUsd"`
}

// Change описывает изменение цены предмета за период.
type Change struct {
	Label   string   `json:"label"`
	Hours   int      `json:"hours"`
	Steam   *float64 `json:"steam,omitempty"`
	CSFloat *float64 `json:"csfloat,omitempty"`
}

// HistoryRow — синхронизированная пара котировок на один момент времени.
type HistoryRow struct {
	CapturedAt   time.Time `json:"capturedAt"`
	SteamCents   int64     `json:"steamCents"`
	CSFloatCents int64     `json:"csfloatCents"`
	Spread       *float64  `json:"spread,omitempty"`
}

// ItemDetail — данные страницы предмета.
type ItemDetail struct {
	Item            domain.Item           `json:"item"`
	Steam           *domain.PriceSnapshot `json:"steam,omitempty"`
	CSFloat         *domain.PriceSnapshot `json:"csfloat,omitempty"`
	Spread          *float64              `json:"spread,omitempty"`
	Changes         []Change              `json:"changes"`
	BaselineCents   *int64                `json:"baselineCents,omitempty"`
	BasketWeightPct float64               `json:"basketWeightPct"`
	Recent          []HistoryRow          `json:"recent"`
}

// ItemPoint — точка ценового ряда.
type ItemPoint struct {
	T time.Time `json:"t"`
	V float64   `json:"v"`
}

// ItemSeries — ряды цен и спреда для графика предмета.
type ItemSeries struct {
	ItemID  int64       `json:"itemId"`
	Period  string      `json:"period"`
	Days    int         `json:"days"`
	Steam   []ItemPoint `json:"steam"`
	CSFloat []ItemPoint `json:"csfloat"`
	Spread  []ItemPoint `json:"spread"`
}
