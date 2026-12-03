package domain

import (
	"context"
	"errors"
	"time"
)

// Ошибки уровня репозитория, которые бизнес-логика умеет различать.
var (
	ErrNotFound  = errors.New("not found")
	ErrDuplicate = errors.New("duplicate")
)

// ItemFilter описывает условия выборки предметов.
type ItemFilter struct {
	ID            int64
	Category      Category
	Search        string
	OnlyBasket    bool
	OnlyMonitored bool
}

// ItemRepository — доступ к справочнику отслеживаемых предметов.
type ItemRepository interface {
	List(ctx context.Context, filter ItemFilter) ([]Item, error)
	Get(ctx context.Context, id int64) (Item, error)
	GetByMarketHashName(ctx context.Context, name string) (Item, error)
	Create(ctx context.Context, item *Item) error
	Update(ctx context.Context, item *Item) error
	Delete(ctx context.Context, id int64) error
	Count(ctx context.Context) (int64, error)
	CountMonitored(ctx context.Context) (int64, error)
}

// PriceRepository — доступ к временным рядам котировок.
type PriceRepository interface {
	SaveBatch(ctx context.Context, snapshots []PriceSnapshot) error
	Quotes(ctx context.Context, filter ItemFilter, previousAt time.Time) ([]ItemQuote, error)
	History(ctx context.Context, itemID int64, since time.Time) ([]PriceSnapshot, error)
	PriceAtOrBefore(ctx context.Context, itemID int64, source Source, at time.Time) (*PriceSnapshot, error)
	Count(ctx context.Context) (int64, error)
}

// IndexRepository — доступ к агрегированным срезам индексов.
type IndexRepository interface {
	Save(ctx context.Context, snapshot IndexSnapshot) error
	SaveBatch(ctx context.Context, snapshots []IndexSnapshot) error
	Latest(ctx context.Context) (*IndexSnapshot, error)
	AtOrBefore(ctx context.Context, at time.Time) (*IndexSnapshot, error)
	First(ctx context.Context) (*IndexSnapshot, error)
	ListSince(ctx context.Context, since time.Time) ([]IndexSnapshot, error)
	Count(ctx context.Context) (int64, error)
}

// BaselineRepository хранит базовые цены предметов корзины.
// Именно они позволяют считать индекс Ласпейреса: CPI = Σ w·(P/P0)·100.
type BaselineRepository interface {
	All(ctx context.Context) (map[int64]int64, error)
	Ensure(ctx context.Context, prices map[int64]int64, fixedAt time.Time) error
}
