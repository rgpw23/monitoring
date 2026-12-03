package domain

import "testing"

func TestItemNormalize(t *testing.T) {
	item := Item{
		MarketHashName: "  AK-47 | Redline (Field-Tested)  ",
		Category:       CategoryWeapon,
		Weight:         0.05,
		InBasket:       true,
	}
	item.Normalize()

	if item.MarketHashName != "AK-47 | Redline (Field-Tested)" {
		t.Fatalf("market_hash_name = %q", item.MarketHashName)
	}
	if item.DisplayName != item.MarketHashName {
		t.Fatalf("display_name = %q, want fallback to market_hash_name", item.DisplayName)
	}
	if err := item.Validate(); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func TestDetectCategory(t *testing.T) {
	tests := []struct {
		name string
		want Category
	}{
		{"Fracture Case", CategoryCase},
		{"Operation Bravo Case", CategoryCase},
		{"AK-47 | Case Hardened (Field-Tested)", CategoryWeapon},
		{"Paris 2023 Legends Sticker Capsule", CategoryCapsule},
		{"★ Karambit | Doppler (Factory New)", CategoryKnife},
		{"★ Sport Gloves | Vice (Field-Tested)", CategoryKnife},
		{"AK-47 | Redline (Field-Tested)", CategoryWeapon},
		{"AWP | Asiimov (Battle-Scarred)", CategoryWeapon},
		{"AWP | Dragon Lore (Factory New)", CategoryWeapon},
	}
	for _, test := range tests {
		if got := DetectCategory(test.name); got != test.want {
			t.Errorf("DetectCategory(%q) = %q, want %q", test.name, got, test.want)
		}
	}
}

func TestItemValidate(t *testing.T) {
	valid := Item{
		MarketHashName: "Fracture Case",
		DisplayName:    "Fracture Case",
		Category:       CategoryCase,
		Weight:         0.1,
		InBasket:       true,
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid item rejected: %v", err)
	}

	tests := []struct {
		name string
		item Item
	}{
		{"empty name", Item{Category: CategoryCase, Weight: 0.1}},
		{"unknown category", Item{MarketHashName: "x", Category: "sticker", Weight: 0.1}},
		{"negative weight", Item{MarketHashName: "x", Category: CategoryCase, Weight: -0.1}},
		{"weight above one", Item{MarketHashName: "x", Category: CategoryCase, Weight: 1.1}},
		{"basket without weight", Item{MarketHashName: "x", Category: CategoryCase, InBasket: true}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.item.Validate(); err == nil {
				t.Fatalf("expected validation error for %+v", test.item)
			}
		})
	}
}
