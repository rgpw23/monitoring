// Package seed наполняет базу стартовым справочником предметов и, в
// демонстрационном режиме, историей котировок для наглядных графиков.
package seed

import (
	"context"
	"errors"
	"fmt"

	"cs2economy/internal/domain"
)

// DefaultItem описывает предмет, который система отслеживает «из коробки».
type DefaultItem struct {
	MarketHashName string
	DisplayName    string
	Category       domain.Category
	Weight         float64
	BasePriceUSD   float64 // ориентир для генерации демо-истории
}

// Defaults — потребительская корзина курсового проекта.
// Веса отражают расходы условного игрока: кейсы и масс-маркет оружие
// составляют основу, капсулы и дорогие предметы — небольшую долю.
var Defaults = []DefaultItem{
	// Кейсы — 50% корзины.
	{"Fracture Case", "Fracture Case", domain.CategoryCase, 0.10, 0.52},
	{"Kilowatt Case", "Kilowatt Case", domain.CategoryCase, 0.09, 0.74},
	{"Dreams & Nightmares Case", "Dreams & Nightmares Case", domain.CategoryCase, 0.08, 1.12},
	{"Gallery Case", "Gallery Case", domain.CategoryCase, 0.07, 0.95},
	{"Revolution Case", "Revolution Case", domain.CategoryCase, 0.06, 0.42},
	{"Danger Zone Case", "Danger Zone Case", domain.CategoryCase, 0.05, 0.38},
	{"Prisma 2 Case", "Prisma 2 Case", domain.CategoryCase, 0.03, 0.49},
	{"CS20 Case", "CS20 Case", domain.CategoryCase, 0.02, 0.44},

	// Оружие масс-маркета и популярные скины — 34%.
	{"AK-47 | Redline (Field-Tested)", "AK-47 | Redline (Field-Tested)", domain.CategoryWeapon, 0.07, 17.80},
	{"AWP | Asiimov (Field-Tested)", "AWP | Asiimov (Field-Tested)", domain.CategoryWeapon, 0.05, 79.00},
	{"M4A1-S | Printstream (Field-Tested)", "M4A1-S | Printstream (Field-Tested)", domain.CategoryWeapon, 0.06, 92.00},
	{"Desert Eagle | Printstream (Field-Tested)", "Desert Eagle | Printstream (Field-Tested)", domain.CategoryWeapon, 0.04, 38.50},
	{"USP-S | Kill Confirmed (Minimal Wear)", "USP-S | Kill Confirmed (Minimal Wear)", domain.CategoryWeapon, 0.04, 74.00},
	{"Glock-18 | Water Elemental (Minimal Wear)", "Glock-18 | Water Elemental (Minimal Wear)", domain.CategoryWeapon, 0.03, 9.60},
	{"MP9 | Hot Rod (Factory New)", "MP9 | Hot Rod (Factory New)", domain.CategoryWeapon, 0.03, 21.50},
	{"AK-47 | Slate (Field-Tested)", "AK-47 | Slate (Field-Tested)", domain.CategoryWeapon, 0.02, 2.30},

	// Капсулы — 9%.
	{"CS20 Sticker Capsule", "CS20 Sticker Capsule", domain.CategoryCapsule, 0.03, 0.72},
	{"Stockholm 2021 Legends Sticker Capsule", "Stockholm 2021 Legends Sticker Capsule", domain.CategoryCapsule, 0.02, 1.35},
	{"10 Year Birthday Sticker Capsule", "10 Year Birthday Sticker Capsule", domain.CategoryCapsule, 0.02, 0.88},
	{"Paris 2023 Legends Sticker Capsule", "Paris 2023 Legends Sticker Capsule", domain.CategoryCapsule, 0.02, 1.05},

	// Ножи и перчатки — 7% (дорогие предметы с малым весом).
	{"★ Karambit | Doppler (Factory New)", "★ Karambit | Doppler (Factory New)", domain.CategoryKnife, 0.04, 1260.00},
	{"★ Sport Gloves | Pandora's Box (Field-Tested)", "★ Sport Gloves | Pandora's Box (Field-Tested)", domain.CategoryKnife, 0.02, 1680.00},
	{"★ Butterfly Knife | Forest DDPAT (Field-Tested)", "★ Butterfly Knife | Forest DDPAT (Field-Tested)", domain.CategoryKnife, 0.01, 790.00},
}

// CatalogExtras — популярные предметы, которые сразу видны на странице
// «Рынок», но не входят в мониторинг и потребительскую корзину. Пользователь
// может добавить любой из них в наблюдение одним нажатием.
var CatalogExtras = []DefaultItem{
	// Кейсы.
	{"Chroma 2 Case", "Chroma 2 Case", domain.CategoryCase, 0, 0.58},
	{"Chroma 3 Case", "Chroma 3 Case", domain.CategoryCase, 0, 0.62},
	{"Gamma Case", "Gamma Case", domain.CategoryCase, 0, 0.98},
	{"Gamma 2 Case", "Gamma 2 Case", domain.CategoryCase, 0, 1.15},
	{"Glove Case", "Glove Case", domain.CategoryCase, 0, 1.35},
	{"Spectrum Case", "Spectrum Case", domain.CategoryCase, 0, 1.30},
	{"Spectrum 2 Case", "Spectrum 2 Case", domain.CategoryCase, 0, 1.10},
	{"Clutch Case", "Clutch Case", domain.CategoryCase, 0, 0.56},
	{"Horizon Case", "Horizon Case", domain.CategoryCase, 0, 0.52},
	{"Snakebite Case", "Snakebite Case", domain.CategoryCase, 0, 0.46},
	{"Operation Broken Fang Case", "Operation Broken Fang Case", domain.CategoryCase, 0, 2.95},
	{"Operation Riptide Case", "Operation Riptide Case", domain.CategoryCase, 0, 1.08},

	// Оружие.
	{"AK-47 | Fire Serpent (Field-Tested)", "AK-47 | Fire Serpent (Field-Tested)", domain.CategoryWeapon, 0, 950.00},
	{"AK-47 | Vulcan (Field-Tested)", "AK-47 | Vulcan (Field-Tested)", domain.CategoryWeapon, 0, 220.00},
	{"AK-47 | Bloodsport (Field-Tested)", "AK-47 | Bloodsport (Field-Tested)", domain.CategoryWeapon, 0, 30.00},
	{"AK-47 | Neon Rider (Field-Tested)", "AK-47 | Neon Rider (Field-Tested)", domain.CategoryWeapon, 0, 45.00},
	{"AWP | Dragon Lore (Field-Tested)", "AWP | Dragon Lore (Field-Tested)", domain.CategoryWeapon, 0, 6500.00},
	{"AWP | Medusa (Field-Tested)", "AWP | Medusa (Field-Tested)", domain.CategoryWeapon, 0, 1800.00},
	{"AWP | Hyper Beast (Field-Tested)", "AWP | Hyper Beast (Field-Tested)", domain.CategoryWeapon, 0, 45.00},
	{"AWP | Neo-Noir (Field-Tested)", "AWP | Neo-Noir (Field-Tested)", domain.CategoryWeapon, 0, 32.00},
	{"AWP | Wildfire (Field-Tested)", "AWP | Wildfire (Field-Tested)", domain.CategoryWeapon, 0, 42.00},
	{"M4A4 | Howl (Field-Tested)", "M4A4 | Howl (Field-Tested)", domain.CategoryWeapon, 0, 4200.00},
	{"M4A4 | The Emperor (Field-Tested)", "M4A4 | The Emperor (Field-Tested)", domain.CategoryWeapon, 0, 35.00},
	{"M4A1-S | Hyper Beast (Field-Tested)", "M4A1-S | Hyper Beast (Field-Tested)", domain.CategoryWeapon, 0, 25.00},
	{"M4A1-S | Golden Coil (Field-Tested)", "M4A1-S | Golden Coil (Field-Tested)", domain.CategoryWeapon, 0, 28.00},
	{"Desert Eagle | Blaze (Factory New)", "Desert Eagle | Blaze (Factory New)", domain.CategoryWeapon, 0, 650.00},
	{"Desert Eagle | Code Red (Field-Tested)", "Desert Eagle | Code Red (Field-Tested)", domain.CategoryWeapon, 0, 45.00},
	{"Glock-18 | Fade (Factory New)", "Glock-18 | Fade (Factory New)", domain.CategoryWeapon, 0, 1200.00},
	{"Glock-18 | Neo-Noir (Field-Tested)", "Glock-18 | Neo-Noir (Field-Tested)", domain.CategoryWeapon, 0, 18.00},
	{"USP-S | Printstream (Field-Tested)", "USP-S | Printstream (Field-Tested)", domain.CategoryWeapon, 0, 38.00},
	{"SSG 08 | Dragonfire (Field-Tested)", "SSG 08 | Dragonfire (Field-Tested)", domain.CategoryWeapon, 0, 20.00},

	// Капсулы.
	{"Copenhagen 2024 Legends Sticker Capsule", "Copenhagen 2024 Legends Sticker Capsule", domain.CategoryCapsule, 0, 1.20},
	{"Copenhagen 2024 Contenders Sticker Capsule", "Copenhagen 2024 Contenders Sticker Capsule", domain.CategoryCapsule, 0, 0.55},
	{"Paris 2023 Contenders Sticker Capsule", "Paris 2023 Contenders Sticker Capsule", domain.CategoryCapsule, 0, 0.50},
	{"Rio 2022 Legends Sticker Capsule", "Rio 2022 Legends Sticker Capsule", domain.CategoryCapsule, 0, 0.90},
	{"Rio 2022 Contenders Sticker Capsule", "Rio 2022 Contenders Sticker Capsule", domain.CategoryCapsule, 0, 0.45},
	{"Antwerp 2022 Legends Sticker Capsule", "Antwerp 2022 Legends Sticker Capsule", domain.CategoryCapsule, 0, 0.85},
	{"Stockholm 2021 Contenders Sticker Capsule", "Stockholm 2021 Contenders Sticker Capsule", domain.CategoryCapsule, 0, 0.45},
	{"Berlin 2019 Legends Sticker Capsule", "Berlin 2019 Legends Sticker Capsule", domain.CategoryCapsule, 0, 1.60},

	// Ножи и перчатки.
	{"★ Karambit | Fade (Factory New)", "★ Karambit | Fade (Factory New)", domain.CategoryKnife, 0, 2200.00},
	{"★ Karambit | Case Hardened (Field-Tested)", "★ Karambit | Case Hardened (Field-Tested)", domain.CategoryKnife, 0, 1400.00},
	{"★ M9 Bayonet | Doppler (Factory New)", "★ M9 Bayonet | Doppler (Factory New)", domain.CategoryKnife, 0, 1300.00},
	{"★ Bayonet | Tiger Tooth (Factory New)", "★ Bayonet | Tiger Tooth (Factory New)", domain.CategoryKnife, 0, 700.00},
	{"★ Butterfly Knife | Fade (Factory New)", "★ Butterfly Knife | Fade (Factory New)", domain.CategoryKnife, 0, 2800.00},
	{"★ Talon Knife | Marble Fade (Factory New)", "★ Talon Knife | Marble Fade (Factory New)", domain.CategoryKnife, 0, 1200.00},
	{"★ Skeleton Knife | Slaughter (Factory New)", "★ Skeleton Knife | Slaughter (Factory New)", domain.CategoryKnife, 0, 900.00},
	{"★ Flip Knife | Doppler (Factory New)", "★ Flip Knife | Doppler (Factory New)", domain.CategoryKnife, 0, 550.00},
	{"★ Sport Gloves | Vice (Field-Tested)", "★ Sport Gloves | Vice (Field-Tested)", domain.CategoryKnife, 0, 1100.00},
	{"★ Specialist Gloves | Crimson Kimono (Field-Tested)", "★ Specialist Gloves | Crimson Kimono (Field-Tested)", domain.CategoryKnife, 0, 900.00},
	{"★ Driver Gloves | King Snake (Field-Tested)", "★ Driver Gloves | King Snake (Field-Tested)", domain.CategoryKnife, 0, 700.00},
	{"★ Hand Wraps | Cobalt Skulls (Field-Tested)", "★ Hand Wraps | Cobalt Skulls (Field-Tested)", domain.CategoryKnife, 0, 650.00},
}

// EnsureItems создаёт отсутствующие предметы каталога.
// Возвращает полный список предметов и число добавленных.
func EnsureItems(ctx context.Context, repo domain.ItemRepository) ([]domain.Item, int, error) {
	existing, err := repo.List(ctx, domain.ItemFilter{})
	if err != nil {
		return nil, 0, fmt.Errorf("load items for seed: %w", err)
	}
	known := make(map[string]struct{}, len(existing))
	for _, item := range existing {
		known[item.MarketHashName] = struct{}{}
	}

	created := 0
	ensure := func(preset DefaultItem, monitored bool) error {
		if _, ok := known[preset.MarketHashName]; ok {
			return nil
		}
		item := domain.Item{
			MarketHashName: preset.MarketHashName,
			DisplayName:    preset.DisplayName,
			Category:       preset.Category,
			Weight:         preset.Weight,
			InBasket:       preset.Weight > 0,
			Monitored:      monitored,
		}
		if err := repo.Create(ctx, &item); err != nil {
			if errors.Is(err, domain.ErrDuplicate) {
				return nil
			}
			return fmt.Errorf("seed item %q: %w", preset.MarketHashName, err)
		}
		created++
		return nil
	}

	for _, preset := range Defaults {
		if err := ensure(preset, true); err != nil {
			return nil, created, err
		}
	}
	for _, preset := range CatalogExtras {
		if err := ensure(preset, false); err != nil {
			return nil, created, err
		}
	}

	items, err := repo.List(ctx, domain.ItemFilter{})
	if err != nil {
		return nil, created, err
	}
	return items, created, nil
}

// BasePrice возвращает ориентировочную цену предмета для демо-генерации.
func BasePrice(item domain.Item) float64 {
	for _, preset := range Defaults {
		if preset.MarketHashName == item.MarketHashName {
			return preset.BasePriceUSD
		}
	}
	for _, preset := range CatalogExtras {
		if preset.MarketHashName == item.MarketHashName {
			return preset.BasePriceUSD
		}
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
