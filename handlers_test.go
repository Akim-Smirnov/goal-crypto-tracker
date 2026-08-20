package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestGoalHandlersCreateListUpdateDelete(t *testing.T) {
	server := newTestServer(t)

	createResponse := performJSONRequest(t, server, http.MethodPost, "/api/goals", Goal{
		Ticker:        "mnt",
		Name:          "Mantle",
		TargetType:    TargetTypeCoinAmount,
		TargetAmount:  10000,
		CurrentAmount: 2500,
	})
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d: %s", createResponse.Code, http.StatusCreated, createResponse.Body.String())
	}
	var created Goal
	decodeResponse(t, createResponse, &created)
	if created.ID == "" {
		t.Fatal("expected created goal id")
	}
	if created.Ticker != "MNT" {
		t.Fatalf("created ticker = %q, want MNT", created.Ticker)
	}

	listResponse := performJSONRequest(t, server, http.MethodGet, "/api/goals", nil)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d", listResponse.Code, http.StatusOK)
	}
	var goals []Goal
	decodeResponse(t, listResponse, &goals)
	if len(goals) != 1 {
		t.Fatalf("goals length = %d, want 1", len(goals))
	}

	updateResponse := performJSONRequest(t, server, http.MethodPut, "/api/goals/"+created.ID, Goal{
		Ticker:        "mnt",
		Name:          "Mantle updated",
		TargetType:    TargetTypeMoneyAmount,
		TargetAmount:  5000,
		CurrentAmount: 3000,
	})
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("update status = %d, want %d: %s", updateResponse.Code, http.StatusOK, updateResponse.Body.String())
	}
	var updated Goal
	decodeResponse(t, updateResponse, &updated)
	if updated.TargetType != TargetTypeMoneyAmount {
		t.Fatalf("target type = %q, want %q", updated.TargetType, TargetTypeMoneyAmount)
	}

	deleteResponse := performJSONRequest(t, server, http.MethodDelete, "/api/goals/"+created.ID, nil)
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d", deleteResponse.Code, http.StatusNoContent)
	}
}

func TestGoalHandlersReturnValidationErrors(t *testing.T) {
	server := newTestServer(t)

	response := performJSONRequest(t, server, http.MethodPost, "/api/goals", Goal{
		Ticker:       "",
		TargetType:   TargetTypeCoinAmount,
		TargetAmount: 100,
	})
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}

	response = performRawRequest(server, http.MethodPost, "/api/goals", []byte(`{"bad"`))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid json status = %d, want %d", response.Code, http.StatusBadRequest)
	}

	response = performJSONRequest(t, server, http.MethodDelete, "/api/goals/missing", nil)
	if response.Code != http.StatusNotFound {
		t.Fatalf("missing delete status = %d, want %d", response.Code, http.StatusNotFound)
	}
}

func TestDashboardHandlerReturnsInvestmentStats(t *testing.T) {
	server := newTestServer(t)

	created := createTestGoal(t, server, Goal{
		Ticker:        "MNT",
		CoinGeckoID:   "mantle",
		CoinPaprikaID: "mnt-mantle",
		MarketSymbol:  "MNT-USDT",
		TargetType:    TargetTypeCoinAmount,
		TargetAmount:  10000,
		CurrentAmount: 2500,
	})
	_, err := server.purchases.Create(Purchase{
		GoalID:      created.ID,
		Ticker:      "MNT",
		AmountCoins: 1000,
		PriceUSD:    0.5,
		FeeUSD:      2,
	})
	if err != nil {
		t.Fatalf("Create purchase: %v", err)
	}
	primeDashboardCache(server, server.store.List(), map[string]PricePoint{
		priceCacheKey(created): {
			CoinGeckoID:   "mantle",
			CoinPaprikaID: "mnt-mantle",
			MarketSymbol:  "MNT-USDT",
			Source:        "test",
			PriceUSD:      1,
			LastUpdatedAt: time.Now().UTC(),
		},
	}, RatePoint{Value: 90, Source: "test", UpdatedAt: time.Now().UTC()})

	response := performJSONRequest(t, server, http.MethodGet, "/api/dashboard", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("dashboard status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	var dashboard DashboardResponse
	decodeResponse(t, response, &dashboard)

	if len(dashboard.Goals) != 1 {
		t.Fatalf("dashboard goals = %d, want 1", len(dashboard.Goals))
	}
	assertClose(t, dashboard.Goals[0].Investment.TotalInvestedUSD, 502)
	assertClose(t, dashboard.Goals[0].Investment.UnrealizedPnLUSD, 498)
	assertClose(t, dashboard.Summary.TotalInvestedUSD, 502)
	assertClose(t, dashboard.Summary.TotalPnLUSD, 498)
}

func TestPurchaseHandlersCreateListDelete(t *testing.T) {
	server := newTestServer(t)
	goal := createTestGoal(t, server, Goal{
		Ticker:       "MNT",
		TargetType:   TargetTypeCoinAmount,
		TargetAmount: 10000,
	})

	createResponse := performJSONRequest(t, server, http.MethodPost, "/api/purchases", Purchase{
		GoalID:      goal.ID,
		Ticker:      "mnt",
		AmountCoins: 10,
		PriceUSD:    0.5,
	})
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create purchase status = %d, want %d: %s", createResponse.Code, http.StatusCreated, createResponse.Body.String())
	}
	var created Purchase
	decodeResponse(t, createResponse, &created)
	if created.ID == "" {
		t.Fatal("expected purchase id")
	}
	if created.Ticker != "MNT" {
		t.Fatalf("purchase ticker = %q, want MNT", created.Ticker)
	}

	listResponse := performJSONRequest(t, server, http.MethodGet, "/api/purchases?goalId="+goal.ID, nil)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list purchases status = %d, want %d", listResponse.Code, http.StatusOK)
	}
	var purchases []Purchase
	decodeResponse(t, listResponse, &purchases)
	if len(purchases) != 1 {
		t.Fatalf("purchases length = %d, want 1", len(purchases))
	}

	deleteResponse := performJSONRequest(t, server, http.MethodDelete, "/api/purchases/"+created.ID, nil)
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete purchase status = %d, want %d", deleteResponse.Code, http.StatusNoContent)
	}
}

func TestPurchaseHandlersRejectUnknownGoal(t *testing.T) {
	server := newTestServer(t)

	response := performJSONRequest(t, server, http.MethodPost, "/api/purchases", Purchase{
		GoalID:      "missing",
		Ticker:      "MNT",
		AmountCoins: 10,
		PriceUSD:    0.5,
	})
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestDeleteGoalRemovesRelatedPurchases(t *testing.T) {
	server := newTestServer(t)
	goal := createTestGoal(t, server, Goal{
		Ticker:       "MNT",
		TargetType:   TargetTypeCoinAmount,
		TargetAmount: 10000,
	})
	_, err := server.purchases.Create(Purchase{
		GoalID:      goal.ID,
		Ticker:      "MNT",
		AmountCoins: 10,
		PriceUSD:    0.5,
	})
	if err != nil {
		t.Fatalf("Create purchase: %v", err)
	}

	response := performJSONRequest(t, server, http.MethodDelete, "/api/goals/"+goal.ID, nil)
	if response.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d", response.Code, http.StatusNoContent)
	}
	if server.store.Exists(goal.ID) {
		t.Fatal("expected goal to be deleted")
	}
	if got := len(server.purchases.List(goal.ID)); got != 0 {
		t.Fatalf("related purchases = %d, want 0", got)
	}
}

func TestSearchCoinsHandlerIgnoresShortQuery(t *testing.T) {
	server := newTestServer(t)

	response := performJSONRequest(t, server, http.MethodGet, "/api/coins/search?q=m", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	var results []CoinSearchResult
	decodeResponse(t, response, &results)
	if len(results) != 0 {
		t.Fatalf("results length = %d, want 0", len(results))
	}
}

func newTestServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()

	goals, err := NewGoalStore(filepath.Join(dir, "goals.json"))
	if err != nil {
		t.Fatalf("NewGoalStore: %v", err)
	}
	prices, err := NewLastPriceStore(filepath.Join(dir, "prices.json"))
	if err != nil {
		t.Fatalf("NewLastPriceStore: %v", err)
	}
	history, err := NewHistoryStore(filepath.Join(dir, "history.json"))
	if err != nil {
		t.Fatalf("NewHistoryStore: %v", err)
	}
	purchases, err := NewPurchaseStore(filepath.Join(dir, "purchases.json"))
	if err != nil {
		t.Fatalf("NewPurchaseStore: %v", err)
	}

	return NewServer(goals, NewPriceService(http.DefaultClient, prices), history, purchases)
}

func createTestGoal(t *testing.T, server *Server, goal Goal) Goal {
	t.Helper()
	created, err := server.store.Create(goal)
	if err != nil {
		t.Fatalf("Create goal: %v", err)
	}
	return created
}

func primeDashboardCache(server *Server, goals []Goal, prices map[string]PricePoint, rate RatePoint) {
	server.prices.mu.Lock()
	defer server.prices.mu.Unlock()

	server.prices.cache = priceCache{
		key:      goalsCacheKey(goals),
		prices:   clonePrices(prices),
		rate:     rate,
		cachedAt: time.Now().UTC(),
	}
}

func performJSONRequest(t *testing.T, server *Server, method string, target string, payload any) *httptest.ResponseRecorder {
	t.Helper()

	var body []byte
	if payload != nil {
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
	}
	return performRawRequest(server, method, target, body)
}

func performRawRequest(server *Server, method string, target string, body []byte) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	server.RegisterRoutes(mux)

	request := httptest.NewRequest(method, target, bytes.NewReader(body))
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	return response
}

func decodeResponse(t *testing.T, response *httptest.ResponseRecorder, target any) {
	t.Helper()
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		t.Fatalf("Decode response: %v, body: %s", err, response.Body.String())
	}
}
