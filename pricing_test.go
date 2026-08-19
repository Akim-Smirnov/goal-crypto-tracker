package main

import (
	"context"
	"testing"
	"time"
)

type fakePriceProvider struct {
	name  string
	price PricePoint
	found bool
	err   error
}

func (p fakePriceProvider) Name() string {
	return p.name
}

func (p fakePriceProvider) FetchPrice(ctx context.Context, goal Goal, now time.Time) (PricePoint, bool, error) {
	return p.price, p.found, p.err
}

func TestNormalizeMarketSymbolDefaultsToUSDT(t *testing.T) {
	if got := normalizeMarketSymbol("", "mnt"); got != "MNT-USDT" {
		t.Fatalf("market symbol = %q, want MNT-USDT", got)
	}
	if got := normalizeMarketSymbol("btc-usdt", "BTC"); got != "BTC-USDT" {
		t.Fatalf("market symbol = %q, want BTC-USDT", got)
	}
}

func TestMergeCoinSearchResultsCombinesProviderIDs(t *testing.T) {
	results := mergeCoinSearchResults(
		[]CoinSearchResult{
			{Ticker: "MNT", Name: "Mantle", CoinGeckoID: "mantle", Source: "CoinGecko", Rank: 51},
		},
		[]CoinSearchResult{
			{Ticker: "MNT", Name: "Mantle", CoinPaprikaID: "mnt-mantle", Source: "CoinPaprika", Rank: 50},
		},
	)

	if len(results) != 1 {
		t.Fatalf("results length = %d, want 1", len(results))
	}
	if results[0].CoinGeckoID != "mantle" {
		t.Fatalf("CoinGecko ID = %q, want mantle", results[0].CoinGeckoID)
	}
	if results[0].CoinPaprikaID != "mnt-mantle" {
		t.Fatalf("CoinPaprika ID = %q, want mnt-mantle", results[0].CoinPaprikaID)
	}
	if results[0].Source != "CoinGecko + CoinPaprika" {
		t.Fatalf("source = %q, want combined provider names", results[0].Source)
	}
	if results[0].Rank != 50 {
		t.Fatalf("rank = %d, want best rank 50", results[0].Rank)
	}
}

func TestFetchPriceWithFallbackUsesLastSavedPrice(t *testing.T) {
	dir := t.TempDir()
	store, err := NewLastPriceStore(dir + "/prices.json")
	if err != nil {
		t.Fatalf("NewLastPriceStore: %v", err)
	}

	goal := Goal{
		Ticker:        "MNT",
		CoinGeckoID:   "mantle",
		CoinPaprikaID: "mnt-mantle",
		MarketSymbol:  "MNT-USDT",
	}
	cached := PricePoint{
		CoinGeckoID:   goal.CoinGeckoID,
		CoinPaprikaID: goal.CoinPaprikaID,
		MarketSymbol:  goal.MarketSymbol,
		Source:        "CoinPaprika",
		PriceUSD:      0.45,
		LastUpdatedAt: time.Now().UTC().Add(-time.Hour),
	}
	if err := store.Save(priceCacheKey(goal), cached); err != nil {
		t.Fatalf("Save: %v", err)
	}

	service := &PriceService{
		lastStore: store,
		providers: []priceProvider{
			fakePriceProvider{name: "CoinGecko", found: false},
			fakePriceProvider{name: "CoinPaprika", found: false},
		},
	}

	price, warning := service.fetchPriceWithFallback(context.Background(), goal, time.Now().UTC())
	if price.PriceUSD != cached.PriceUSD {
		t.Fatalf("price = %f, want %f", price.PriceUSD, cached.PriceUSD)
	}
	if !price.Stale {
		t.Fatal("expected stale cached price")
	}
	if warning == "" {
		t.Fatal("expected warning for cached price fallback")
	}
}
