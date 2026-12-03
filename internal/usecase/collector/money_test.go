package collector

import "testing"

func TestParseUSD(t *testing.T) {
	tests := []struct {
		input string
		want  int64
	}{
		{"$1,234.56", 123456},
		{"$0.03", 3},
		{"$0.04", 4},
		{"$1,234", 123400},
		{"$12.5", 1250},
		{"12,34", 1234},
		{"1.234,56", 123456},
		{" $ 0.99 ", 99},
	}
	for _, test := range tests {
		got, err := ParseUSD(test.input)
		if err != nil {
			t.Fatalf("ParseUSD(%q) error: %v", test.input, err)
		}
		if got != test.want {
			t.Fatalf("ParseUSD(%q) = %d, want %d", test.input, got, test.want)
		}
	}
}

func TestParseUSDInvalid(t *testing.T) {
	for _, input := range []string{"", "Free", "$0.00", "—"} {
		if _, err := ParseUSD(input); err == nil {
			t.Fatalf("ParseUSD(%q) expected error", input)
		}
	}
}

func TestParseVolume(t *testing.T) {
	tests := map[string]int64{
		"1,234":  1234,
		"12 345": 12345,
		"":       0,
		"n/a":    0,
	}
	for input, want := range tests {
		if got := ParseVolume(input); got != want {
			t.Fatalf("ParseVolume(%q) = %d, want %d", input, got, want)
		}
	}
}
