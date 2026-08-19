package main

import (
	"math"
	"testing"
	"time"
)

func TestBuildGoalProgressForCoinAmountTarget(t *testing.T) {
	goal := Goal{
		Ticker:        "MNT",
		CoinGeckoID:   "mantle",
		TargetType:    TargetTypeCoinAmount,
		TargetAmount:  10000,
		CurrentAmount: 2400,
	}
	price := PricePoint{CoinGeckoID: "mantle", PriceUSD: 0.92, LastUpdatedAt: time.Now()}
	rate := RatePoint{Value: 93}

	progress := BuildGoalProgress(goal, price, rate)

	assertClose(t, progress.TargetCoins, 10000)
	assertClose(t, progress.RemainingCoins, 7600)
	assertClose(t, progress.CurrentUSD, 2208)
	assertClose(t, progress.RemainingUSD, 6992)
	assertClose(t, progress.CurrentRUB, 205344)
	assertClose(t, progress.ProgressPercent, 24)
}

func TestBuildGoalProgressForMoneyAmountTarget(t *testing.T) {
	goal := Goal{
		Ticker:        "MNT",
		CoinGeckoID:   "mantle",
		TargetType:    TargetTypeMoneyAmount,
		TargetAmount:  5000,
		CurrentAmount: 2500,
	}
	price := PricePoint{CoinGeckoID: "mantle", PriceUSD: 1.25, LastUpdatedAt: time.Now()}
	rate := RatePoint{Value: 90}

	progress := BuildGoalProgress(goal, price, rate)

	assertClose(t, progress.TargetUSD, 5000)
	assertClose(t, progress.TargetCoins, 4000)
	assertClose(t, progress.CurrentUSD, 3125)
	assertClose(t, progress.RemainingUSD, 1875)
	assertClose(t, progress.RemainingCoins, 1500)
	assertClose(t, progress.ProgressPercent, 62.5)
}

func TestBuildGoalProgressCapsCompletedGoal(t *testing.T) {
	goal := Goal{
		Ticker:        "BTC",
		CoinGeckoID:   "bitcoin",
		TargetType:    TargetTypeCoinAmount,
		TargetAmount:  1,
		CurrentAmount: 2,
	}
	price := PricePoint{CoinGeckoID: "bitcoin", PriceUSD: 100000, LastUpdatedAt: time.Now()}
	rate := RatePoint{Value: 80}

	progress := BuildGoalProgress(goal, price, rate)

	assertClose(t, progress.RemainingCoins, 0)
	assertClose(t, progress.RemainingUSD, 0)
	assertClose(t, progress.ProgressPercent, 100)
}

func TestBuildGoalProgressKeepsUSDWhenRubRateUnavailable(t *testing.T) {
	goal := Goal{
		Ticker:        "ETH",
		CoinGeckoID:   "ethereum",
		TargetType:    TargetTypeMoneyAmount,
		TargetAmount:  1000,
		CurrentAmount: 0.25,
	}
	price := PricePoint{CoinGeckoID: "ethereum", PriceUSD: 2000, LastUpdatedAt: time.Now()}
	rate := RatePoint{Value: 0}

	progress := BuildGoalProgress(goal, price, rate)

	assertClose(t, progress.CurrentUSD, 500)
	assertClose(t, progress.RemainingUSD, 500)
	assertClose(t, progress.CurrentRUB, 0)
	if progress.CalculationWarning == "" {
		t.Fatal("expected warning when USD/RUB rate is unavailable")
	}
}

func TestBuildSummarySkipsUnavailablePrices(t *testing.T) {
	items := []GoalProgress{
		{
			Price:           PricePoint{PriceUSD: 2},
			CurrentUSD:      20,
			CurrentRUB:      1800,
			TargetUSD:       100,
			TargetRUB:       9000,
			RemainingUSD:    80,
			RemainingRUB:    7200,
			ProgressPercent: 20,
		},
		{
			Price: PricePoint{PriceUSD: 0},
		},
	}

	summary := BuildSummary(items)

	assertClose(t, summary.TotalCurrentUSD, 20)
	assertClose(t, summary.TotalRemainingUSD, 80)
	assertClose(t, summary.AverageProgress, 20)
	if summary.TrackedGoalsCount != 2 {
		t.Fatalf("tracked goals count = %d, want 2", summary.TrackedGoalsCount)
	}
	if summary.UnavailableGoalCount != 1 {
		t.Fatalf("unavailable goals count = %d, want 1", summary.UnavailableGoalCount)
	}
}

func assertClose(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 0.000001 {
		t.Fatalf("got %f, want %f", got, want)
	}
}
