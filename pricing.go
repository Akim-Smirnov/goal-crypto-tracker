package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	coinGeckoSimplePriceURL = "https://api.coingecko.com/api/v3/simple/price"
	cbrDailyRatesURL        = "https://www.cbr.ru/scripts/XML_daily.asp"
)

type PriceService struct {
	client *http.Client
	mu     sync.Mutex
	cache  priceCache
}

type priceCache struct {
	coinIDs  string
	prices   map[string]PricePoint
	rate     RatePoint
	cachedAt time.Time
}

func NewPriceService(client *http.Client) *PriceService {
	return &PriceService{client: client}
}

func (s *PriceService) BuildDashboard(ctx context.Context, goals []Goal, now time.Time) (DashboardResponse, error) {
	coinIDs := uniqueCoinIDs(goals)
	prices, rate, warnings := s.fetchMarketData(ctx, coinIDs, now)

	progress := make([]GoalProgress, 0, len(goals))
	for _, goal := range goals {
		price, ok := prices[goal.CoinGeckoID]
		if !ok {
			price = PricePoint{
				CoinGeckoID:       goal.CoinGeckoID,
				UnavailableReason: "CoinGecko did not return this coin",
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

func (s *PriceService) fetchMarketData(ctx context.Context, coinIDs []string, now time.Time) (map[string]PricePoint, RatePoint, []string) {
	cacheKey := strings.Join(coinIDs, ",")

	s.mu.Lock()
	if s.cache.cachedAt.After(now.Add(-60*time.Second)) && s.cache.coinIDs == cacheKey {
		prices := clonePrices(s.cache.prices)
		rate := s.cache.rate
		s.mu.Unlock()
		return prices, rate, nil
	}
	s.mu.Unlock()

	var warnings []string
	prices, err := s.fetchCryptoPrices(ctx, coinIDs)
	if err != nil {
		warnings = append(warnings, "Не удалось загрузить цены CoinGecko")
		prices = map[string]PricePoint{}
	}

	rate, err := s.fetchUSDToRUB(ctx)
	if err != nil {
		warnings = append(warnings, "Не удалось загрузить курс USD/RUB")
		rate = RatePoint{Source: "CBR", UpdatedAt: now}
	}

	if len(warnings) == 0 {
		s.mu.Lock()
		s.cache = priceCache{
			coinIDs:  cacheKey,
			prices:   clonePrices(prices),
			rate:     rate,
			cachedAt: now,
		}
		s.mu.Unlock()
	}

	return prices, rate, warnings
}

func (s *PriceService) fetchCryptoPrices(ctx context.Context, coinIDs []string) (map[string]PricePoint, error) {
	result := make(map[string]PricePoint, len(coinIDs))
	if len(coinIDs) == 0 {
		return result, nil
	}

	query := url.Values{}
	query.Set("ids", strings.Join(coinIDs, ","))
	query.Set("vs_currencies", "usd")
	query.Set("include_24hr_change", "true")
	query.Set("include_last_updated_at", "true")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, coinGeckoSimplePriceURL+"?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, appError(502, "cannot fetch crypto prices: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, appError(502, "CoinGecko returned status %d", resp.StatusCode)
	}

	var body map[string]struct {
		USD           float64  `json:"usd"`
		USD24hChange  *float64 `json:"usd_24h_change"`
		LastUpdatedAt int64    `json:"last_updated_at"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, appError(502, "cannot parse CoinGecko response: %v", err)
	}

	for id, price := range body {
		point := PricePoint{
			CoinGeckoID:   id,
			PriceUSD:      price.USD,
			Change24h:     price.USD24hChange,
			LastUpdatedAt: time.Unix(price.LastUpdatedAt, 0).UTC(),
		}
		if price.LastUpdatedAt == 0 {
			point.LastUpdatedAt = time.Now().UTC()
		}
		result[id] = point
	}
	return result, nil
}

func (s *PriceService) fetchUSDToRUB(ctx context.Context) (RatePoint, error) {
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

func uniqueCoinIDs(goals []Goal) []string {
	seen := make(map[string]bool, len(goals))
	ids := make([]string, 0, len(goals))

	for _, goal := range goals {
		id := normalizeCoinID(goal.CoinGeckoID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}

func clonePrices(source map[string]PricePoint) map[string]PricePoint {
	target := make(map[string]PricePoint, len(source))
	for key, value := range source {
		target[key] = value
	}
	return target
}

func (r RatePoint) String() string {
	return fmt.Sprintf("%.4f %s", r.Value, r.Source)
}
