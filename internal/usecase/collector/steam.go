package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"cs2economy/internal/domain"
)

// SteamClient получает котировки из Steam Community Market.
// Валюта по умолчанию — USD (currency=1), как и требует модель проекта.
type SteamClient struct {
	baseURL   string
	currency  int
	client    *http.Client
	retry     RetryPolicy
	userAgent string
}

// NewSteamClient создаёт клиент Steam Market.
func NewSteamClient(baseURL string, currency int) *SteamClient {
	if baseURL == "" {
		baseURL = "https://steamcommunity.com"
	}
	if currency <= 0 {
		currency = 1
	}
	return &SteamClient{
		baseURL:   strings.TrimRight(baseURL, "/"),
		currency:  currency,
		client:    newHTTPClient(),
		retry:     DefaultRetryPolicy(),
		userAgent: "CS2MarketPulse/1.0 (course project; contact: local)",
	}
}

// Fetch запрашивает текущую цену и объём продаж предмета.
func (c *SteamClient) Fetch(ctx context.Context, marketHashName string) (domain.PriceQuote, error) {
	var quote domain.PriceQuote

	err := c.retry.Do(ctx, func(ctx context.Context) error {
		endpoint := fmt.Sprintf("%s/market/priceoverview/?appid=730&currency=%d&market_hash_name=%s",
			c.baseURL, c.currency, url.QueryEscape(marketHashName))

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return fmt.Errorf("build steam request: %w", err)
		}
		req.Header.Set("User-Agent", c.userAgent)
		req.Header.Set("Accept", "application/json")

		res, err := c.client.Do(req)
		if err != nil {
			return &StatusError{Body: err.Error()}
		}
		defer res.Body.Close()

		if res.StatusCode != http.StatusOK {
			return readStatusError(res)
		}

		var payload struct {
			Success     bool   `json:"success"`
			LowestPrice string `json:"lowest_price"`
			MedianPrice string `json:"median_price"`
			Volume      string `json:"volume"`
		}
		if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&payload); err != nil {
			return fmt.Errorf("decode steam response: %w", err)
		}
		if !payload.Success {
			return fmt.Errorf("steam: предмет %q недоступен", marketHashName)
		}

		price := payload.LowestPrice
		if price == "" {
			price = payload.MedianPrice
		}
		cents, err := ParseUSD(price)
		if err != nil {
			return fmt.Errorf("steam price %q: %w", marketHashName, err)
		}
		quote = domain.PriceQuote{PriceCents: cents, Volume: ParseVolume(payload.Volume)}
		return nil
	})
	if err != nil {
		return domain.PriceQuote{}, fmt.Errorf("steam fetch %q: %w", marketHashName, err)
	}
	return quote, nil
}
