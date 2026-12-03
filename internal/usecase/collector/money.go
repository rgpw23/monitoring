package collector

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// ParseUSD переводит строку цены Steam ("$1,234.56") в центы.
func ParseUSD(value string) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, errors.New("empty price")
	}

	var normalized strings.Builder
	for _, r := range value {
		if unicode.IsDigit(r) || r == '.' || r == ',' {
			normalized.WriteRune(r)
		}
	}
	number := normalized.String()
	if number == "" {
		return 0, fmt.Errorf("invalid price %q", value)
	}

	switch {
	case strings.Contains(number, ".") && strings.Contains(number, ","):
		// Оба разделителя: последний считается десятичным.
		if strings.LastIndex(number, ".") > strings.LastIndex(number, ",") {
			number = strings.ReplaceAll(number, ",", "")
		} else {
			number = strings.ReplaceAll(number, ".", "")
			number = strings.ReplaceAll(number, ",", ".")
		}
	case strings.Contains(number, ","):
		parts := strings.Split(number, ",")
		if len(parts) == 2 && len(parts[1]) <= 2 {
			number = parts[0] + "." + parts[1]
		} else {
			number = strings.ReplaceAll(number, ",", "")
		}
	}

	parsed, err := strconv.ParseFloat(number, 64)
	if err != nil {
		return 0, fmt.Errorf("parse price %q: %w", value, err)
	}
	if parsed <= 0 {
		return 0, fmt.Errorf("non-positive price %q", value)
	}
	cents := int64(math.Round(parsed * 100))
	if cents < 1 {
		cents = 1
	}
	return cents, nil
}

// ParseVolume вытаскивает число продаж из строки вида "1,234".
func ParseVolume(value string) int64 {
	var digits strings.Builder
	for _, r := range value {
		if unicode.IsDigit(r) {
			digits.WriteRune(r)
		}
	}
	if digits.Len() == 0 {
		return 0
	}
	parsed, err := strconv.ParseInt(digits.String(), 10, 64)
	if err != nil || parsed < 0 {
		return 0
	}
	return parsed
}
