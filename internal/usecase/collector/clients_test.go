package collector

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

func TestSteamClientFetch(t *testing.T) {
	var query url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"success":true,"lowest_price":"$12.34","median_price":"$12.00","volume":"1,234"}`)
	}))
	defer server.Close()

	client := NewSteamClient(server.URL, 1)
	client.retry = RetryPolicy{Attempts: 1}
	quote, err := client.Fetch(context.Background(), "AK-47 | Redline (Field-Tested)")
	if err != nil {
		t.Fatalf("fetch error: %v", err)
	}
	if quote.PriceCents != 1234 {
		t.Fatalf("price = %d, want 1234", quote.PriceCents)
	}
	if quote.Volume != 1234 {
		t.Fatalf("volume = %d, want 1234", quote.Volume)
	}
	if query.Get("appid") != "730" {
		t.Fatalf("appid = %q", query.Get("appid"))
	}
	if query.Get("currency") != "1" {
		t.Fatalf("currency = %q", query.Get("currency"))
	}
	if query.Get("market_hash_name") != "AK-47 | Redline (Field-Tested)" {
		t.Fatalf("market_hash_name = %q", query.Get("market_hash_name"))
	}
}

func TestSteamClientRetriesTooManyRequests(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"success":true,"lowest_price":"$1.00","volume":"5"}`)
	}))
	defer server.Close()

	client := NewSteamClient(server.URL, 1)
	client.retry = RetryPolicy{Attempts: 3, BaseDelay: time.Millisecond, MaxDelay: 5 * time.Millisecond}
	quote, err := client.Fetch(context.Background(), "Item")
	if err != nil {
		t.Fatalf("fetch error: %v", err)
	}
	if quote.PriceCents != 100 {
		t.Fatalf("price = %d, want 100", quote.PriceCents)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
}

func TestSteamClientUnavailableItem(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"success":false}`)
	}))
	defer server.Close()

	client := NewSteamClient(server.URL, 1)
	client.retry = RetryPolicy{Attempts: 1}
	if _, err := client.Fetch(context.Background(), "Unknown"); err == nil {
		t.Fatal("expected error for unavailable item")
	}
}

func TestCSFloatClientFetchMedian(t *testing.T) {
	var authorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Get("Authorization")
		fmt.Fprint(w, `{"data":[{"price":1200},{"price":1000},{"price":1100}]}`)
	}))
	defer server.Close()

	client := NewCSFloatClient(server.URL, "secret-key")
	client.retry = RetryPolicy{Attempts: 1}
	quote, err := client.Fetch(context.Background(), "Item")
	if err != nil {
		t.Fatalf("fetch error: %v", err)
	}
	if quote.PriceCents != 1100 {
		t.Fatalf("median = %d, want 1100", quote.PriceCents)
	}
	if authorization != "secret-key" {
		t.Fatalf("authorization = %q", authorization)
	}
}

func TestDecodeCSFloatListingsShapes(t *testing.T) {
	cases := []string{
		`[{"price":100}]`,
		`{"data":[{"price":100}]}`,
		`{"listings":[{"price":100}]}`,
	}
	for _, body := range cases {
		listings, err := decodeCSFloatListings([]byte(body))
		if err != nil {
			t.Fatalf("decode %s: %v", body, err)
		}
		if len(listings) != 1 || listings[0].Price != 100 {
			t.Fatalf("decode %s = %+v", body, listings)
		}
	}
}
