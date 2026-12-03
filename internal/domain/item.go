// Package domain содержит бизнес-сущности и контракты предметной области.
// Слой не зависит от инфраструктуры (HTTP, PostgreSQL) и описывает только
// правила, по которым живёт система мониторинга экономики CS2.
package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Category — товарная категория предмета внутри экосистемы CS2.
type Category string

const (
	CategoryCase    Category = "case"
	CategoryWeapon  Category = "weapon"
	CategoryCapsule Category = "capsule"
	CategoryKnife   Category = "knife"
)

// AllCategories перечисляет категории в порядке отображения в интерфейсе.
var AllCategories = []Category{
	CategoryCase,
	CategoryWeapon,
	CategoryCapsule,
	CategoryKnife,
}

// Valid сообщает, поддерживается ли категория системой.
func (c Category) Valid() bool {
	switch c {
	case CategoryCase, CategoryWeapon, CategoryCapsule, CategoryKnife:
		return true
	default:
		return false
	}
}

// Label возвращает человекочитаемое название категории.
func (c Category) Label() string {
	switch c {
	case CategoryCase:
		return "Кейсы"
	case CategoryWeapon:
		return "Оружие"
	case CategoryCapsule:
		return "Капсулы"
	case CategoryKnife:
		return "Ножи и перчатки"
	default:
		return string(c)
	}
}

// Item — предмет каталога торговой площадки Steam.
// Monitored показывает, добавлен ли предмет в личный список наблюдения;
// каталог может содержать предметы, которые ещё не отслеживаются.
type Item struct {
	ID             int64     `json:"id"`
	MarketHashName string    `json:"marketHashName"`
	DisplayName    string    `json:"displayName"`
	Category       Category  `json:"category"`
	Weight         float64   `json:"weight"` // доля предмета в потребительской корзине, 0..1
	InBasket       bool      `json:"inBasket"`
	Monitored      bool      `json:"monitored"`
	IconURL        string    `json:"iconUrl,omitempty"`
	CreatedAt      time.Time `json:"createdAt,omitempty"`
	UpdatedAt      time.Time `json:"updatedAt,omitempty"`
}

// DetectCategory угадывает категорию по market_hash_name. Нужна, чтобы
// при добавлении предмета не приходилось вручную выбирать категорию и
// чтобы форма не подставляла «Кейсы» по умолчанию.
func DetectCategory(marketHashName string) Category {
	name := strings.ToLower(strings.TrimSpace(marketHashName))
	switch {
	case strings.HasSuffix(name, " case"),
		strings.HasSuffix(name, " crate"):
		return CategoryCase
	case strings.HasSuffix(name, " capsule"):
		return CategoryCapsule
	case strings.HasPrefix(name, "★"),
		strings.Contains(name, "knife"),
		strings.Contains(name, "bayonet"),
		strings.Contains(name, "karambit"),
		strings.Contains(name, "gloves"),
		strings.Contains(name, "hand wraps"):
		return CategoryKnife
	default:
		return CategoryWeapon
	}
}

// Normalize приводит пользовательский ввод к аккуратному виду.
func (i *Item) Normalize() {
	i.MarketHashName = strings.TrimSpace(i.MarketHashName)
	i.DisplayName = strings.TrimSpace(i.DisplayName)
	i.IconURL = strings.TrimSpace(i.IconURL)
	if i.DisplayName == "" {
		i.DisplayName = i.MarketHashName
	}
}

// Validate проверяет инварианты предмета перед сохранением.
func (i Item) Validate() error {
	if i.MarketHashName == "" {
		return errors.New("укажите market_hash_name предмета")
	}
	if !i.Category.Valid() {
		return errors.New("неизвестная категория предмета")
	}
	if i.Weight < 0 || i.Weight > 1 {
		return errors.New("вес предмета должен находиться в диапазоне 0–1")
	}
	if i.InBasket && i.Weight <= 0 {
		return errors.New("для предмета в корзине вес должен быть больше нуля")
	}
	return nil
}

// String реализует fmt.Stringer для логов.
func (i Item) String() string {
	return fmt.Sprintf("%s (%s)", i.DisplayName, i.MarketHashName)
}

// WeightPct возвращает вес в процентах.
func (i Item) WeightPct() float64 { return i.Weight * 100 }
