package main

import "time"

const (
	TargetTypeCoinAmount  = "coin_amount"
	TargetTypeMoneyAmount = "money_amount"
)

type Goal struct {
	ID            string    `json:"id"`
	Ticker        string    `json:"ticker"`
	Name          string    `json:"name"`
	CoinGeckoID   string    `json:"coinGeckoId,omitempty"`
	CoinPaprikaID string    `json:"coinPaprikaId,omitempty"`
	MarketSymbol  string    `json:"marketSymbol,omitempty"`
	TargetType    string    `json:"targetType"`
	TargetAmount  float64   `json:"targetAmount"`
	CurrentAmount float64   `json:"currentAmount"`
	Note          string    `json:"note"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type PricePoint struct {
	CoinGeckoID       string    `json:"coinGeckoId"`
	CoinPaprikaID     string    `json:"coinPaprikaId,omitempty"`
	MarketSymbol      string    `json:"marketSymbol,omitempty"`
	Source            string    `json:"source,omitempty"`
	PriceUSD          float64   `json:"priceUsd"`
	Change24h         *float64  `json:"change24h,omitempty"`
	LastUpdatedAt     time.Time `json:"lastUpdatedAt"`
	Stale             bool      `json:"stale,omitempty"`
	UnavailableReason string    `json:"unavailableReason,omitempty"`
}

type DashboardResponse struct {
	Goals     []GoalProgress `json:"goals"`
	Summary   Summary        `json:"summary"`
	USDToRUB  RatePoint      `json:"usdToRub"`
	UpdatedAt time.Time      `json:"updatedAt"`
	Warnings  []string       `json:"warnings,omitempty"`
}

type GoalProgress struct {
	Goal               Goal            `json:"goal"`
	Price              PricePoint      `json:"price"`
	Investment         InvestmentStats `json:"investment"`
	TargetCoins        float64         `json:"targetCoins"`
	CurrentCoins       float64         `json:"currentCoins"`
	RemainingCoins     float64         `json:"remainingCoins"`
	TargetUSD          float64         `json:"targetUsd"`
	CurrentUSD         float64         `json:"currentUsd"`
	RemainingUSD       float64         `json:"remainingUsd"`
	TargetRUB          float64         `json:"targetRub"`
	CurrentRUB         float64         `json:"currentRub"`
	RemainingRUB       float64         `json:"remainingRub"`
	ProgressPercent    float64         `json:"progressPercent"`
	CalculationWarning string          `json:"calculationWarning,omitempty"`
}

type Summary struct {
	TotalCurrentUSD      float64 `json:"totalCurrentUsd"`
	TotalCurrentRUB      float64 `json:"totalCurrentRub"`
	TotalTargetUSD       float64 `json:"totalTargetUsd"`
	TotalTargetRUB       float64 `json:"totalTargetRub"`
	TotalRemainingUSD    float64 `json:"totalRemainingUsd"`
	TotalRemainingRUB    float64 `json:"totalRemainingRub"`
	TotalInvestedUSD     float64 `json:"totalInvestedUsd"`
	TotalInvestedRUB     float64 `json:"totalInvestedRub"`
	TotalPnLUSD          float64 `json:"totalPnlUsd"`
	TotalPnLRUB          float64 `json:"totalPnlRub"`
	TotalPnLPercent      float64 `json:"totalPnlPercent"`
	AverageProgress      float64 `json:"averageProgress"`
	TrackedGoalsCount    int     `json:"trackedGoalsCount"`
	UnavailableGoalCount int     `json:"unavailableGoalCount"`
}

type RatePoint struct {
	Value     float64   `json:"value"`
	Source    string    `json:"source"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type CoinSearchResult struct {
	Ticker        string `json:"ticker"`
	Name          string `json:"name"`
	CoinGeckoID   string `json:"coinGeckoId,omitempty"`
	CoinPaprikaID string `json:"coinPaprikaId,omitempty"`
	MarketSymbol  string `json:"marketSymbol,omitempty"`
	Source        string `json:"source"`
	Rank          int    `json:"rank,omitempty"`
}

type ProgressSnapshot struct {
	ID              string    `json:"id"`
	GoalID          string    `json:"goalId"`
	Ticker          string    `json:"ticker"`
	PriceSource     string    `json:"priceSource,omitempty"`
	PriceUSD        float64   `json:"priceUsd"`
	CurrentCoins    float64   `json:"currentCoins"`
	TargetCoins     float64   `json:"targetCoins"`
	CurrentUSD      float64   `json:"currentUsd"`
	CurrentRUB      float64   `json:"currentRub"`
	RemainingUSD    float64   `json:"remainingUsd"`
	RemainingRUB    float64   `json:"remainingRub"`
	ProgressPercent float64   `json:"progressPercent"`
	CreatedAt       time.Time `json:"createdAt"`
}

type Purchase struct {
	ID          string    `json:"id"`
	GoalID      string    `json:"goalId"`
	Ticker      string    `json:"ticker"`
	AmountCoins float64   `json:"amountCoins"`
	PriceUSD    float64   `json:"priceUsd"`
	FeeUSD      float64   `json:"feeUsd"`
	Note        string    `json:"note"`
	PurchasedAt time.Time `json:"purchasedAt"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type InvestmentStats struct {
	PurchaseCount        int     `json:"purchaseCount"`
	TotalPurchasedCoins  float64 `json:"totalPurchasedCoins"`
	TotalInvestedUSD     float64 `json:"totalInvestedUsd"`
	TotalInvestedRUB     float64 `json:"totalInvestedRub"`
	AverageEntryUSD      float64 `json:"averageEntryUsd"`
	CurrentValueUSD      float64 `json:"currentValueUsd"`
	CurrentValueRUB      float64 `json:"currentValueRub"`
	UnrealizedPnLUSD     float64 `json:"unrealizedPnlUsd"`
	UnrealizedPnLRUB     float64 `json:"unrealizedPnlRub"`
	UnrealizedPnLPercent float64 `json:"unrealizedPnlPercent"`
}
