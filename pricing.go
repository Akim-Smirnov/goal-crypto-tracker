package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	coinGeckoSimplePriceURL    = "https://api.coingecko.com/api/v3/simple/price"
	coinGeckoSearchURL         = "https://api.coingecko.com/api/v3/search"
	coinPaprikaTickerURL       = "https://api.coinpaprika.com/v1/tickers"
	coinPaprikaSearchURL       = "https://api.coinpaprika.com/v1/search/"
	kuCoinTickerURL            = "https://api.kucoin.com/api/v1/market/orderbook/level1"
	okxTickerURL               = "https://www.okx.com/api/v5/market/ticker"
	cbrDailyRatesURL           = "https://www.cbr.ru/scripts/XML_daily.asp"
	cbrDailyJSONURL            = "https://www.cbr-xml-daily.ru/daily_json.js"
	priceFreshDuration         = 60 * time.Second
	maxCoinSearchResultsPerAPI = 8
)

type PriceService struct {
	client    *http.Client
	lastStore *LastPriceStore
	providers []priceProvider

	mu    sync.Mutex
	cache priceCache
}

type priceCache struct {
	key      string
	prices   map[string]PricePoint
	rate     RatePoint
	warnings []string
	cachedAt time.Time
}

type priceProvider interface {
	Name() string
	FetchPrice(ctx context.Context, goal Goal, now time.Time) (PricePoint, bool, error)
}

func NewPriceService(client *http.Client, lastStore *LastPriceStore) *PriceService {
	return &PriceService{
		client:    client,
		lastStore: lastStore,
		providers: []priceProvider{
			coinGeckoProvider{client: client},
			coinPaprikaProvider{client: client},
			kuCoinProvider{client: client},
			okxProvider{client: client},
		},
	}
}

func (s *PriceService) BuildDashboard(ctx context.Context, goals []Goal, now time.Time) (DashboardResponse, error) {
	prices, rate, warnings := s.fetchMarketData(ctx, goals, now)

	progress := make([]GoalProgress, 0, len(goals))
	for _, goal := range goals {
		key := priceCacheKey(goal)
		price, ok := prices[key]
		if !ok {
			price = PricePoint{
				CoinGeckoID:       goal.CoinGeckoID,
				CoinPaprikaID:     goal.CoinPaprikaID,
				MarketSymbol:      goal.MarketSymbol,
				UnavailableReason: "price is unavailable",
			}
		}
		progress = append(progress, BuildGoalProgress(goal, price, rate))
	}

	return DashboardResponse{
		Goals:     progress,
		Summary:   BuildSummary(progress),
		USDToRUB:  rate,
		UpdatedAt: now,
		Warnings:  warnings,
	}, nil
}

func (s *PriceService) SearchCoins(ctx context.Context, query string) ([]CoinSearchResult, error) {
	cgResults, cgErr := s.searchCoinGecko(ctx, query)
	cpResults, cpErr := s.searchCoinPaprika(ctx, query)
	if cgErr != nil && cpErr != nil {
		return nil, appError(502, "coin search providers are unavailable")
	}

	return mergeCoinSearchResults(cgResults, cpResults), nil
}

func (s *PriceService) fetchMarketData(ctx context.Context, goals []Goal, now time.Time) (map[string]PricePoint, RatePoint, []string) {
	cacheKey := goalsCacheKey(goals)

	s.mu.Lock()
	if s.cache.cachedAt.After(now.Add(-priceFreshDuration)) && s.cache.key == cacheKey {
		prices := clonePrices(s.cache.prices)
		rate := s.cache.rate
		warnings := append([]string(nil), s.cache.warnings...)
		s.mu.Unlock()
		return prices, rate, warnings
	}
	s.mu.Unlock()

	warnings := make([]string, 0)
	prices := make(map[string]PricePoint, len(goals))

	for _, goal := range goals {
		key := priceCacheKey(goal)
		price, warning := s.fetchPriceWithFallback(ctx, goal, now)
		if warning != "" {
			warnings = append(warnings, warning)
		}
		if price.PriceUSD > 0 {
			prices[key] = price
		}
	}

	rate, err := s.fetchUSDToRUB(ctx)
	if err != nil {
		warnings = append(warnings, "USD/RUB rate is unavailable")
		rate = RatePoint{Source: "CBR", UpdatedAt: now}
	}

	warnings = uniqueStrings(warnings)

	s.mu.Lock()
	s.cache = priceCache{
		key:      cacheKey,
		prices:   clonePrices(prices),
		rate:     rate,
		warnings: append([]string(nil), warnings...),
		cachedAt: now,
	}
	s.mu.Unlock()

	return prices, rate, warnings
}

func (s *PriceService) fetchPriceWithFallback(ctx context.Context, goal Goal, now time.Time) (PricePoint, string) {
	var providerNames []string
	for _, provider := range s.providers {
		providerNames = append(providerNames, provider.Name())
		price, found, err := provider.FetchPrice(ctx, goal, now)
		if err != nil || !found || price.PriceUSD <= 0 {
			continue
		}

		price.CoinGeckoID = goal.CoinGeckoID
		price.CoinPaprikaID = goal.CoinPaprikaID
		price.MarketSymbol = goal.MarketSymbol
		price.Source = provider.Name()
		_ = s.lastStore.Save(priceCacheKey(goal), price)
		return price, ""
	}

	if cached, ok := s.lastStore.Get(priceCacheKey(goal)); ok && cached.PriceUSD > 0 {
		cached.Stale = true
		return cached, fmt.Sprintf("%s uses the last saved price", goal.Ticker)
	}

	return PricePoint{
		CoinGeckoID:       goal.CoinGeckoID,
		CoinPaprikaID:     goal.CoinPaprikaID,
		MarketSymbol:      goal.MarketSymbol,
		UnavailableReason: fmt.Sprintf("tried: %s", strings.Join(providerNames, ", ")),
	}, fmt.Sprintf("%s price is unavailable", goal.Ticker)
}

func (s *PriceService) fetchUSDToRUB(ctx context.Context) (RatePoint, error) {
	rate, err := s.fetchUSDToRUBFromCBR(ctx)
	if err == nil {
		return rate, nil
	}

	fallbackRate, fallbackErr := s.fetchUSDToRUBFromDailyJSON(ctx)
	if fallbackErr == nil {
		return fallbackRate, nil
	}

	return RatePoint{}, appError(502, "USD/RUB providers are unavailable")
}

func (s *PriceService) fetchUSDToRUBFromCBR(ctx context.Context) (RatePoint, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cbrDailyRatesURL, nil)
	if err != nil {
		return RatePoint{}, err
	}
	req.Header.Set("Accept", "application/xml")

	resp, err := s.client.Do(req)
	if err != nil {
		return RatePoint{}, appError(502, "cannot fetch USD/RUB rate: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return RatePoint{}, appError(502, "CBR returned status %d", resp.StatusCode)
	}

	var payload cbrValCurs
	if err := xml.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return RatePoint{}, appError(502, "cannot parse CBR response: %v", err)
	}

	for _, valute := range payload.Valutes {
		if strings.EqualFold(valute.CharCode, "USD") {
			value, err := parseCBRFloat(valute.Value)
			if err != nil {
				return RatePoint{}, appError(502, "cannot parse USD/RUB value: %v", err)
			}
			nominal := float64(valute.Nominal)
			if nominal <= 0 {
				nominal = 1
			}
			return RatePoint{
				Value:     value / nominal,
				Source:    "CBR",
				UpdatedAt: payload.Date.Time,
			}, nil
		}
	}

	return RatePoint{}, appError(502, "USD rate was not found in CBR response")
}

func (s *PriceService) fetchUSDToRUBFromDailyJSON(ctx context.Context) (RatePoint, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cbrDailyJSONURL, nil)
	if err != nil {
		return RatePoint{}, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return RatePoint{}, appError(502, "cannot fetch fallback USD/RUB rate: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return RatePoint{}, appError(502, "fallback USD/RUB source returned status %d", resp.StatusCode)
	}

	var payload struct {
		Date   time.Time `json:"Date"`
		Valute struct {
			USD struct {
				Nominal int     `json:"Nominal"`
				Value   float64 `json:"Value"`
			} `json:"USD"`
		} `json:"Valute"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return RatePoint{}, appError(502, "cannot parse fallback USD/RUB response: %v", err)
	}

	nominal := float64(payload.Valute.USD.Nominal)
	if nominal <= 0 {
		nominal = 1
	}
	if payload.Valute.USD.Value <= 0 {
		return RatePoint{}, appError(502, "fallback USD/RUB value is empty")
	}

	return RatePoint{
		Value:     payload.Valute.USD.Value / nominal,
		Source:    "CBR JSON",
		UpdatedAt: payload.Date.UTC(),
	}, nil
}

func (s *PriceService) searchCoinGecko(ctx context.Context, query string) ([]CoinSearchResult, error) {
	values := url.Values{}
	values.Set("query", query)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, coinGeckoSearchURL+"?"+values.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, appError(502, "CoinGecko search returned status %d", resp.StatusCode)
	}

	var payload struct {
		Coins []struct {
			ID            string `json:"id"`
			Name          string `json:"name"`
			Symbol        string `json:"symbol"`
			MarketCapRank *int   `json:"market_cap_rank"`
		} `json:"coins"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}

	results := make([]CoinSearchResult, 0, minInt(len(payload.Coins), maxCoinSearchResultsPerAPI))
	for _, coin := range payload.Coins {
		rank := 0
		if coin.MarketCapRank != nil {
			rank = *coin.MarketCapRank
		}
		ticker := normalizeTicker(coin.Symbol)
		results = append(results, CoinSearchResult{
			Ticker:       ticker,
			Name:         coin.Name,
			CoinGeckoID:  normalizeCoinID(coin.ID),
			MarketSymbol: ticker + "-USDT",
			Source:       "CoinGecko",
			Rank:         rank,
		})
		if len(results) >= maxCoinSearchResultsPerAPI {
			break
		}
	}
	return results, nil
}

func (s *PriceService) searchCoinPaprika(ctx context.Context, query string) ([]CoinSearchResult, error) {
	values := url.Values{}
	values.Set("q", query)
	values.Set("c", "currencies")
	values.Set("limit", strconv.Itoa(maxCoinSearchResultsPerAPI))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, coinPaprikaSearchURL+"?"+values.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, appError(502, "CoinPaprika search returned status %d", resp.StatusCode)
	}

	var payload struct {
		Currencies []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Symbol   string `json:"symbol"`
			Rank     int    `json:"rank"`
			IsActive bool   `json:"is_active"`
		} `json:"currencies"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}

	results := make([]CoinSearchResult, 0, len(payload.Currencies))
	for _, coin := range payload.Currencies {
		if !coin.IsActive {
			continue
		}
		ticker := normalizeTicker(coin.Symbol)
		results = append(results, CoinSearchResult{
			Ticker:        ticker,
			Name:          coin.Name,
			CoinPaprikaID: normalizeCoinID(coin.ID),
			MarketSymbol:  ticker + "-USDT",
			Source:        "CoinPaprika",
			Rank:          coin.Rank,
		})
	}
	return results, nil
}

type coinGeckoProvider struct {
	client *http.Client
}

func (p coinGeckoProvider) Name() string {
	return "CoinGecko"
}

func (p coinGeckoProvider) FetchPrice(ctx context.Context, goal Goal, now time.Time) (PricePoint, bool, error) {
	id := normalizeCoinID(goal.CoinGeckoID)
	if id == "" {
		return PricePoint{}, false, nil
	}

	values := url.Values{}
	values.Set("ids", id)
	values.Set("vs_currencies", "usd")
	values.Set("include_24hr_change", "true")
	values.Set("include_last_updated_at", "true")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, coinGeckoSimplePriceURL+"?"+values.Encode(), nil)
	if err != nil {
		return PricePoint{}, false, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return PricePoint{}, false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PricePoint{}, false, appError(502, "CoinGecko returned status %d", resp.StatusCode)
	}

	var body map[string]struct {
		USD           float64  `json:"usd"`
		USD24hChange  *float64 `json:"usd_24h_change"`
		LastUpdatedAt int64    `json:"last_updated_at"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return PricePoint{}, false, err
	}

	price, ok := body[id]
	if !ok || price.USD <= 0 {
		return PricePoint{}, false, nil
	}

	updatedAt := now
	if price.LastUpdatedAt > 0 {
		updatedAt = time.Unix(price.LastUpdatedAt, 0).UTC()
	}
	return PricePoint{
		CoinGeckoID:   id,
		PriceUSD:      price.USD,
		Change24h:     price.USD24hChange,
		LastUpdatedAt: updatedAt,
	}, true, nil
}

type coinPaprikaProvider struct {
	client *http.Client
}

func (p coinPaprikaProvider) Name() string {
	return "CoinPaprika"
}

func (p coinPaprikaProvider) FetchPrice(ctx context.Context, goal Goal, now time.Time) (PricePoint, bool, error) {
	id := normalizeCoinID(goal.CoinPaprikaID)
	if id == "" {
		return PricePoint{}, false, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, coinPaprikaTickerURL+"/"+url.PathEscape(id), nil)
	if err != nil {
		return PricePoint{}, false, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return PricePoint{}, false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return PricePoint{}, false, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PricePoint{}, false, appError(502, "CoinPaprika returned status %d", resp.StatusCode)
	}

	var payload struct {
		ID          string    `json:"id"`
		LastUpdated time.Time `json:"last_updated"`
		Quotes      struct {
			USD struct {
				Price            float64  `json:"price"`
				PercentChange24h *float64 `json:"percent_change_24h"`
			} `json:"USD"`
		} `json:"quotes"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return PricePoint{}, false, err
	}

	if payload.Quotes.USD.Price <= 0 {
		return PricePoint{}, false, nil
	}
	updatedAt := payload.LastUpdated
	if updatedAt.IsZero() {
		updatedAt = now
	}
	return PricePoint{
		CoinPaprikaID: id,
		PriceUSD:      payload.Quotes.USD.Price,
		Change24h:     payload.Quotes.USD.PercentChange24h,
		LastUpdatedAt: updatedAt.UTC(),
	}, true, nil
}

type kuCoinProvider struct {
	client *http.Client
}

func (p kuCoinProvider) Name() string {
	return "KuCoin"
}

func (p kuCoinProvider) FetchPrice(ctx context.Context, goal Goal, now time.Time) (PricePoint, bool, error) {
	symbol := normalizeMarketSymbol(goal.MarketSymbol, goal.Ticker)
	if symbol == "" {
		return PricePoint{}, false, nil
	}

	values := url.Values{}
	values.Set("symbol", symbol)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, kuCoinTickerURL+"?"+values.Encode(), nil)
	if err != nil {
		return PricePoint{}, false, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return PricePoint{}, false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PricePoint{}, false, appError(502, "KuCoin returned status %d", resp.StatusCode)
	}

	var payload struct {
		Code string `json:"code"`
		Data struct {
			Time  int64  `json:"time"`
			Price string `json:"price"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return PricePoint{}, false, err
	}
	if payload.Code != "200000" || payload.Data.Price == "" {
		return PricePoint{}, false, nil
	}

	price, err := strconv.ParseFloat(payload.Data.Price, 64)
	if err != nil || price <= 0 {
		return PricePoint{}, false, err
	}

	updatedAt := now
	if payload.Data.Time > 0 {
		updatedAt = time.UnixMilli(payload.Data.Time).UTC()
	}
	return PricePoint{
		MarketSymbol:  symbol,
		PriceUSD:      price,
		LastUpdatedAt: updatedAt,
	}, true, nil
}

type okxProvider struct {
	client *http.Client
}

func (p okxProvider) Name() string {
	return "OKX"
}

func (p okxProvider) FetchPrice(ctx context.Context, goal Goal, now time.Time) (PricePoint, bool, error) {
	symbol := normalizeMarketSymbol(goal.MarketSymbol, goal.Ticker)
	if symbol == "" {
		return PricePoint{}, false, nil
	}

	values := url.Values{}
	values.Set("instId", symbol)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, okxTickerURL+"?"+values.Encode(), nil)
	if err != nil {
		return PricePoint{}, false, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return PricePoint{}, false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PricePoint{}, false, appError(502, "OKX returned status %d", resp.StatusCode)
	}

	var payload struct {
		Code string `json:"code"`
		Data []struct {
			Last string `json:"last"`
			TS   string `json:"ts"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return PricePoint{}, false, err
	}
	if payload.Code != "0" || len(payload.Data) == 0 || payload.Data[0].Last == "" {
		return PricePoint{}, false, nil
	}

	price, err := strconv.ParseFloat(payload.Data[0].Last, 64)
	if err != nil || price <= 0 {
		return PricePoint{}, false, err
	}

	updatedAt := now
	if payload.Data[0].TS != "" {
		if millis, err := strconv.ParseInt(payload.Data[0].TS, 10, 64); err == nil {
			updatedAt = time.UnixMilli(millis).UTC()
		}
	}
	return PricePoint{
		MarketSymbol:  symbol,
		PriceUSD:      price,
		LastUpdatedAt: updatedAt,
	}, true, nil
}

type LastPriceStore struct {
	path   string
	mu     sync.Mutex
	prices map[string]PricePoint
}

func NewLastPriceStore(path string) (*LastPriceStore, error) {
	store := &LastPriceStore{
		path:   path,
		prices: map[string]PricePoint{},
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *LastPriceStore) Get(key string) (PricePoint, bool) {
	if s == nil {
		return PricePoint{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	price, ok := s.prices[key]
	return price, ok
}

func (s *LastPriceStore) Save(key string, price PricePoint) error {
	if s == nil || key == "" || price.PriceUSD <= 0 {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	price.Stale = false
	s.prices[key] = price
	return s.saveLocked()
}

func (s *LastPriceStore) load() error {
	file, err := os.Open(s.path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()

	return json.NewDecoder(file).Decode(&s.prices)
}

func (s *LastPriceStore) saveLocked() error {
	tmp := s.path + ".tmp"
	file, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(s.prices); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

type cbrValCurs struct {
	Date    cbrDate     `xml:"Date,attr"`
	Valutes []cbrValute `xml:"Valute"`
}

type cbrValute struct {
	CharCode string `xml:"CharCode"`
	Nominal  int    `xml:"Nominal"`
	Value    string `xml:"Value"`
}

type cbrDate struct {
	time.Time
}

func (d *cbrDate) UnmarshalXMLAttr(attr xml.Attr) error {
	parsed, err := time.Parse("02.01.2006", attr.Value)
	if err != nil {
		return err
	}
	d.Time = parsed.UTC()
	return nil
}

func parseCBRFloat(value string) (float64, error) {
	return strconv.ParseFloat(strings.ReplaceAll(value, ",", "."), 64)
}

func goalsCacheKey(goals []Goal) string {
	keys := make([]string, 0, len(goals))
	for _, goal := range goals {
		keys = append(keys, priceCacheKey(goal))
	}
	sort.Strings(keys)
	return strings.Join(keys, ";")
}

func priceCacheKey(goal Goal) string {
	return strings.Join([]string{
		normalizeTicker(goal.Ticker),
		normalizeCoinID(goal.CoinGeckoID),
		normalizeCoinID(goal.CoinPaprikaID),
		normalizeMarketSymbol(goal.MarketSymbol, goal.Ticker),
	}, "|")
}

func clonePrices(source map[string]PricePoint) map[string]PricePoint {
	target := make(map[string]PricePoint, len(source))
	for key, value := range source {
		target[key] = value
	}
	return target
}

func mergeCoinSearchResults(groups ...[]CoinSearchResult) []CoinSearchResult {
	merged := make(map[string]CoinSearchResult)
	for _, group := range groups {
		for _, item := range group {
			key := strings.ToUpper(item.Ticker) + "|" + strings.ToLower(item.Name)
			existing, ok := merged[key]
			if !ok {
				merged[key] = item
				continue
			}
			if existing.CoinGeckoID == "" {
				existing.CoinGeckoID = item.CoinGeckoID
			}
			if existing.CoinPaprikaID == "" {
				existing.CoinPaprikaID = item.CoinPaprikaID
			}
			if existing.MarketSymbol == "" {
				existing.MarketSymbol = item.MarketSymbol
			}
			if existing.Rank == 0 || (item.Rank > 0 && item.Rank < existing.Rank) {
				existing.Rank = item.Rank
			}
			existing.Source = mergeSources(existing.Source, item.Source)
			merged[key] = existing
		}
	}

	results := make([]CoinSearchResult, 0, len(merged))
	for _, item := range merged {
		results = append(results, item)
	}
	sort.Slice(results, func(i, j int) bool {
		left := results[i].Rank
		right := results[j].Rank
		if left == 0 {
			left = 1_000_000
		}
		if right == 0 {
			right = 1_000_000
		}
		if left == right {
			return results[i].Ticker < results[j].Ticker
		}
		return left < right
	})
	return results
}

func mergeSources(left, right string) string {
	parts := uniqueStrings([]string{left, right})
	return strings.Join(parts, " + ")
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (r RatePoint) String() string {
	return fmt.Sprintf("%.4f %s", r.Value, r.Source)
}
