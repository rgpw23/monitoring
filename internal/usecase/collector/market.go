package collector

import (
	"context"
	"math"
	"math/rand"
	"sync"
	"time"

	"cs2economy/internal/domain"
)

// Market абстрагирует источник котировок. Реализации: LiveMarket (Steam+CSFloat)
// и DemoMarket (детерминированный случайный рынок для демонстрации без сети).
type Market interface {
	Steam(ctx context.Context, item domain.Item, last *domain.PriceSnapshot) (domain.PriceQuote, error)
	CSFloat(ctx context.Context, item domain.Item, last *domain.PriceSnapshot) (domain.PriceQuote, error)
}

// LiveMarket получает данные из реальных API.
type LiveMarket struct {
	steam   *SteamClient
	csfloat *CSFloatClient
}

// NewLiveMarket создаёт рыночный источник, работающий с внешними API.
func NewLiveMarket(steam *SteamClient, csfloat *CSFloatClient) *LiveMarket {
	return &LiveMarket{steam: steam, csfloat: csfloat}
}

// Steam запрашивает цену Steam Market.
func (m *LiveMarket) Steam(ctx context.Context, item domain.Item, _ *domain.PriceSnapshot) (domain.PriceQuote, error) {
	return m.steam.Fetch(ctx, item.MarketHashName)
}

// CSFloat запрашивает цену P2P-площадки.
func (m *LiveMarket) CSFloat(ctx context.Context, item domain.Item, _ *domain.PriceSnapshot) (domain.PriceQuote, error) {
	return m.csfloat.Fetch(ctx, item.MarketHashName)
}

var _ Market = (*LiveMarket)(nil)

// DemoMarket имитирует рынок: случайное блуждание вокруг последней цены
// с небольшим инфляционным дрейфом. Нужен для запуска проекта без API-ключей
// и для защиты курсовой работы в офлайн-аудитории.
type DemoMarket struct {
	mu  sync.Mutex
	rng *rand.Rand
}

// NewDemoMarket создаёт демонстрационный источник котировок.
func NewDemoMarket() *DemoMarket {
	return &DemoMarket{rng: rand.New(rand.NewSource(time.Now().UnixNano()))}
}

// Steam генерирует цену Steam.
func (m *DemoMarket) Steam(_ context.Context, item domain.Item, last *domain.PriceSnapshot) (domain.PriceQuote, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	base := demoBasePrice(item, last)
	drift := map[domain.Category]float64{
		domain.CategoryCase:    0.00055,
		domain.CategoryWeapon:  0.00022,
		domain.CategoryCapsule: 0.00038,
		domain.CategoryKnife:   0.00012,
	}[item.Category]
	shock := (m.rng.Float64()*2 - 1) * 0.009
	price := base * (1 + drift + shock)
	return domain.PriceQuote{
		PriceCents: max(1, int64(math.Round(price*100))),
		Volume:     int64(50 + m.rng.Intn(5000)),
	}, nil
}

// CSFloat генерирует цену реального доллара с типичным для площадки дисконтом.
func (m *DemoMarket) CSFloat(_ context.Context, item domain.Item, last *domain.PriceSnapshot) (domain.PriceQuote, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	base := demoBasePrice(item, last)
	ratio := map[domain.Category]float64{
		domain.CategoryCase:    1.18,
		domain.CategoryWeapon:  1.16,
		domain.CategoryCapsule: 1.22,
		domain.CategoryKnife:   1.38,
	}[item.Category]
	if ratio == 0 {
		ratio = 1.2
	}
	noise := (m.rng.Float64()*2 - 1) * 0.007
	price := base / (ratio + noise)
	return domain.PriceQuote{
		PriceCents: max(1, int64(math.Round(price*100))),
		Volume:     int64(10 + m.rng.Intn(400)),
	}, nil
}

var _ Market = (*DemoMarket)(nil)

func demoBasePrice(item domain.Item, last *domain.PriceSnapshot) float64 {
	if last != nil && last.PriceCents > 0 {
		return last.PriceUSD()
	}
	switch item.Category {
	case domain.CategoryCase:
		return 0.75
	case domain.CategoryCapsule:
		return 1.1
	case domain.CategoryKnife:
		return 1100
	default:
		return 25
	}
}
