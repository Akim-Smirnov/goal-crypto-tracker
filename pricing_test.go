package main

import (
	"context"
	"io"
	"net/http"
	"strings"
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

func TestCoinGeckoProviderFetchPrice(t *testing.T) {
	now := time.Date(2026, 8, 20, 10, 0, 0, 0, time.UTC)
	client := httpClient(func(req *http.Request) *http.Response {
		if req.URL.Query().Get("ids") != "mantle" {
			t.Fatalf("ids query = %q, want mantle", req.URL.Query().Get("ids"))
		}
		return jsonResponse(http.StatusOK, `{"mantle":{"usd":0.82,"usd_24h_change":3.5,"last_updated_at":1787210400}}`)
	})

	price, found, err := coinGeckoProvider{client: client}.FetchPrice(context.Background(), Goal{CoinGeckoID: "mantle"}, now)
	if err != nil {
		t.Fatalf("FetchPrice: %v", err)
	}
	if !found {
		t.Fatal("expected price to be found")
	}
	assertClose(t, price.PriceUSD, 0.82)
	if price.Change24h == nil {
		t.Fatal("expected 24h change")
	}
	assertClose(t, *price.Change24h, 3.5)
	if !price.LastUpdatedAt.Equal(time.Unix(1787210400, 0).UTC()) {
		t.Fatalf("updated at = %s, want unix timestamp", price.LastUpdatedAt)
	}
}

func TestCoinPaprikaProviderFetchPrice(t *testing.T) {
	now := time.Date(2026, 8, 20, 10, 0, 0, 0, time.UTC)
	client := httpClient(func(req *http.Request) *http.Response {
		if !strings.HasSuffix(req.URL.Path, "/mnt-mantle") {
			t.Fatalf("path = %q, want ticker id suffix", req.URL.Path)
		}
		return jsonResponse(http.StatusOK, `{
			"id":"mnt-mantle",
			"last_updated":"2026-08-20T09:30:00Z",
			"quotes":{"USD":{"price":0.91,"percent_change_24h":-1.2}}
		}`)
	})

	price, found, err := coinPaprikaProvider{client: client}.FetchPrice(context.Background(), Goal{CoinPaprikaID: "mnt-mantle"}, now)
	if err != nil {
		t.Fatalf("FetchPrice: %v", err)
	}
	if !found {
		t.Fatal("expected price to be found")
	}
	assertClose(t, price.PriceUSD, 0.91)
	if price.Change24h == nil {
		t.Fatal("expected 24h change")
	}
	assertClose(t, *price.Change24h, -1.2)
}

func TestCoinPaprikaProviderReturnsNotFound(t *testing.T) {
	client := httpClient(func(req *http.Request) *http.Response {
		return jsonResponse(http.StatusNotFound, `{}`)
	})

	_, found, err := coinPaprikaProvider{client: client}.FetchPrice(context.Background(), Goal{CoinPaprikaID: "missing"}, time.Now().UTC())
	if err != nil {
		t.Fatalf("FetchPrice: %v", err)
	}
	if found {
		t.Fatal("expected missing CoinPaprika ticker to be ignored")
	}
}

func TestKuCoinProviderFetchPrice(t *testing.T) {
	now := time.Date(2026, 8, 20, 10, 0, 0, 0, time.UTC)
	client := httpClient(func(req *http.Request) *http.Response {
		if req.URL.Query().Get("symbol") != "MNT-USDT" {
			t.Fatalf("symbol query = %q, want MNT-USDT", req.URL.Query().Get("symbol"))
		}
		return jsonResponse(http.StatusOK, `{"code":"200000","data":{"time":1787210400000,"price":"0.77"}}`)
	})

	price, found, err := kuCoinProvider{client: client}.FetchPrice(context.Background(), Goal{Ticker: "MNT", MarketSymbol: "MNT-USDT"}, now)
	if err != nil {
		t.Fatalf("FetchPrice: %v", err)
	}
	if !found {
		t.Fatal("expected price to be found")
	}
	assertClose(t, price.PriceUSD, 0.77)
	if !price.LastUpdatedAt.Equal(time.UnixMilli(1787210400000).UTC()) {
		t.Fatalf("updated at = %s, want exchange timestamp", price.LastUpdatedAt)
	}
}

func TestOKXProviderFetchPrice(t *testing.T) {
	client := httpClient(func(req *http.Request) *http.Response {
		if req.URL.Query().Get("instId") != "MNT-USDT" {
			t.Fatalf("instId query = %q, want MNT-USDT", req.URL.Query().Get("instId"))
		}
		return jsonResponse(http.StatusOK, `{"code":"0","data":[{"last":"0.79","ts":"1787210400000"}]}`)
	})

	price, found, err := okxProvider{client: client}.FetchPrice(context.Background(), Goal{Ticker: "MNT", MarketSymbol: "MNT-USDT"}, time.Now().UTC())
	if err != nil {
		t.Fatalf("FetchPrice: %v", err)
	}
	if !found {
		t.Fatal("expected price to be found")
	}
	assertClose(t, price.PriceUSD, 0.79)
}

func TestPriceServiceSearchCoinsMergesProviders(t *testing.T) {
	service := &PriceService{client: httpClient(func(req *http.Request) *http.Response {
		switch req.URL.Host {
		case "api.coingecko.com":
			return jsonResponse(http.StatusOK, `{"coins":[{"id":"mantle","name":"Mantle","symbol":"mnt","market_cap_rank":51}]}`)
		case "api.coinpaprika.com":
			return jsonResponse(http.StatusOK, `{"currencies":[{"id":"mnt-mantle","name":"Mantle","symbol":"MNT","rank":50,"is_active":true}]}`)
		default:
			t.Fatalf("unexpected host: %s", req.URL.Host)
			return jsonResponse(http.StatusNotFound, `{}`)
		}
	})}

	results, err := service.SearchCoins(context.Background(), "mnt")
	if err != nil {
		t.Fatalf("SearchCoins: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("results length = %d, want 1", len(results))
	}
	if results[0].CoinGeckoID != "mantle" || results[0].CoinPaprikaID != "mnt-mantle" {
		t.Fatalf("merged ids = %q/%q, want both provider ids", results[0].CoinGeckoID, results[0].CoinPaprikaID)
	}
}

func TestFetchUSDToRUBFromCBR(t *testing.T) {
	service := &PriceService{client: httpClient(func(req *http.Request) *http.Response {
		return xmlResponse(http.StatusOK, `<ValCurs Date="20.08.2026"><Valute><CharCode>USD</CharCode><Nominal>1</Nominal><Value>80,5000</Value></Valute></ValCurs>`)
	})}

	rate, err := service.fetchUSDToRUBFromCBR(context.Background())
	if err != nil {
		t.Fatalf("fetchUSDToRUBFromCBR: %v", err)
	}
	assertClose(t, rate.Value, 80.5)
	if rate.Source != "CBR" {
		t.Fatalf("source = %q, want CBR", rate.Source)
	}
}

func TestFetchUSDToRUBUsesJSONFallback(t *testing.T) {
	service := &PriceService{client: httpClient(func(req *http.Request) *http.Response {
		if req.URL.Host == "www.cbr.ru" {
			return xmlResponse(http.StatusInternalServerError, `<error/>`)
		}
		if req.URL.Host == "www.cbr-xml-daily.ru" {
			return jsonResponse(http.StatusOK, `{"Date":"2026-08-20T11:30:00+03:00","Valute":{"USD":{"Nominal":1,"Value":81.25}}}`)
		}
		t.Fatalf("unexpected host: %s", req.URL.Host)
		return jsonResponse(http.StatusNotFound, `{}`)
	})}

	rate, err := service.fetchUSDToRUB(context.Background())
	if err != nil {
		t.Fatalf("fetchUSDToRUB: %v", err)
	}
	assertClose(t, rate.Value, 81.25)
	if rate.Source != "CBR JSON" {
		t.Fatalf("source = %q, want CBR JSON", rate.Source)
	}
}

type roundTripFunc func(req *http.Request) *http.Response

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req), nil
}

func httpClient(handler func(req *http.Request) *http.Response) *http.Client {
	return &http.Client{Transport: roundTripFunc(handler)}
}

func jsonResponse(status int, body string) *http.Response {
	return bodyResponse(status, "application/json", body)
}

func xmlResponse(status int, body string) *http.Response {
	return bodyResponse(status, "application/xml", body)
}

func bodyResponse(status int, contentType string, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{contentType}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}
