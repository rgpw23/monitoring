package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"cs2economy/internal/domain"
)

// CSFloatClient получает P2P-котировки в реальных долларах.
type CSFloatClient struct {
	baseURL   string
	apiKey    string
	client    *http.Client
	retry     RetryPolicy
	userAgent string
}

// NewCSFloatClient создаёт клиент CSFloat.
// Для поиска листингов требуется API-ключ аккаунта CSFloat.
func NewCSFloatClient(baseURL, apiKey string) *CSFloatClient {
	if baseURL == "" {
		baseURL = "https://csfloat.com"
	}
	return &CSFloatClient{
		baseURL:   strings.TrimRight(baseURL, "/"),
		apiKey:    strings.TrimSpace(apiKey),
		client:    newHTTPClient(),
		retry:     DefaultRetryPolicy(),
		userAgent: "CS2MarketPulse/1.0 (course project)",
	}
}

type csfloatListing struct {
	Price int64 `json:"price"` // в центах
}

// Fetch возвращает медианную цену нескольких самых дешёвых листингов.
func (c *CSFloatClient) Fetch(ctx context.Context, marketHashName string) (domain.PriceQuote, error) {
	var quote domain.PriceQuote

	err := c.retry.Do(ctx, func(ctx context.Context) error {
		endpoint := fmt.Sprintf("%s/api/v1/listings?market_hash_name=%s&limit=7&sort_by=lowest_price&type=buy_now",
			c.baseURL, url.QueryEscape(marketHashName))

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return fmt.Errorf("build csfloat request: %w", err)
		}
		req.Header.Set("User-Agent", c.userAgent)
		req.Header.Set("Accept", "application/json")
		if c.apiKey != "" {
			req.Header.Set("Authorization", c.apiKey)
		}

		res, err := c.client.Do(req)
		if err != nil {
			return &StatusError{Body: err.Error()}
		}
		defer res.Body.Close()

		if res.StatusCode != http.StatusOK {
			return readStatusError(res)
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
		if err != nil {
			return fmt.Errorf("read csfloat response: %w", err)
		}

		listings, err := decodeCSFloatListings(body)
		if err != nil {
			return fmt.Errorf("decode csfloat response: %w", err)
		}
		prices := make([]int64, 0, len(listings))
		for _, listing := range listings {
			if listing.Price > 0 {
				prices = append(prices, listing.Price)
			}
		}
		if len(prices) == 0 {
			return fmt.Errorf("csfloat: нет активных листингов для %q", marketHashName)
		}
		sort.Slice(prices, func(i, j int) bool { return prices[i] < prices[j] })
		median := prices[len(prices)/2]
		quote = domain.PriceQuote{PriceCents: median, Volume: int64(len(prices))}
		return nil
	})
	if err != nil {
		return domain.PriceQuote{}, fmt.Errorf("csfloat fetch %q: %w", marketHashName, err)
	}
	return quote, nil
}

// decodeCSFloatListings поддерживает несколько форм ответа API.
func decodeCSFloatListings(body []byte) ([]csfloatListing, error) {
	var direct []csfloatListing
	if err := json.Unmarshal(body, &direct); err == nil && len(direct) > 0 {
		return direct, nil
	}

	var wrapped struct {
		Data     []csfloatListing `json:"data"`
		Listings []csfloatListing `json:"listings"`
	}
	if err := json.Unmarshal(body, &wrapped); err != nil {
		return nil, err
	}
	if len(wrapped.Data) > 0 {
		return wrapped.Data, nil
	}
	if len(wrapped.Listings) > 0 {
		return wrapped.Listings, nil
	}
	return nil, fmt.Errorf("пустой список листингов")
}
