package main

import "math"

func BuildGoalProgress(goal Goal, price PricePoint, usdToRub RatePoint) GoalProgress {
	progress := GoalProgress{
		Goal:         goal,
		Price:        price,
		CurrentCoins: goal.CurrentAmount,
	}

	if price.PriceUSD <= 0 {
		progress.CalculationWarning = "price is unavailable"
		return progress
	}

	progress.CurrentUSD = goal.CurrentAmount * price.PriceUSD
	if usdToRub.Value > 0 {
		progress.CurrentRUB = progress.CurrentUSD * usdToRub.Value
	}

	switch goal.TargetType {
	case TargetTypeCoinAmount:
		progress.TargetCoins = goal.TargetAmount
		progress.TargetUSD = goal.TargetAmount * price.PriceUSD
		progress.RemainingCoins = maxFloat(goal.TargetAmount-goal.CurrentAmount, 0)
		progress.RemainingUSD = progress.RemainingCoins * price.PriceUSD
	case TargetTypeMoneyAmount:
		progress.TargetUSD = goal.TargetAmount
		progress.TargetCoins = goal.TargetAmount / price.PriceUSD
		progress.RemainingUSD = maxFloat(goal.TargetAmount-progress.CurrentUSD, 0)
		progress.RemainingCoins = progress.RemainingUSD / price.PriceUSD
	}

	if usdToRub.Value > 0 {
		progress.TargetRUB = progress.TargetUSD * usdToRub.Value
		progress.RemainingRUB = progress.RemainingUSD * usdToRub.Value
	} else {
		progress.CalculationWarning = "USD/RUB rate is unavailable"
	}
	progress.ProgressPercent = boundedPercent(progress.CurrentUSD, progress.TargetUSD)
	return progress
}

func BuildSummary(progress []GoalProgress) Summary {
	var summary Summary
	summary.TrackedGoalsCount = len(progress)

	for _, item := range progress {
		if item.Price.PriceUSD <= 0 {
			summary.UnavailableGoalCount++
			continue
		}

		summary.TotalCurrentUSD += item.CurrentUSD
		summary.TotalCurrentRUB += item.CurrentRUB
		summary.TotalTargetUSD += item.TargetUSD
		summary.TotalTargetRUB += item.TargetRUB
		summary.TotalRemainingUSD += item.RemainingUSD
		summary.TotalRemainingRUB += item.RemainingRUB
		summary.TotalInvestedUSD += item.Investment.TotalInvestedUSD
		summary.TotalInvestedRUB += item.Investment.TotalInvestedRUB
		summary.TotalPnLUSD += item.Investment.UnrealizedPnLUSD
		summary.TotalPnLRUB += item.Investment.UnrealizedPnLRUB
	}

	summary.AverageProgress = boundedPercent(summary.TotalCurrentUSD, summary.TotalTargetUSD)
	summary.TotalPnLPercent = signedPercent(summary.TotalPnLUSD, summary.TotalInvestedUSD)
	return summary
}

func AddInvestmentStats(progress []GoalProgress, purchases []Purchase, usdToRub RatePoint) []GoalProgress {
	byGoal := make(map[string][]Purchase)
	for _, purchase := range purchases {
		byGoal[purchase.GoalID] = append(byGoal[purchase.GoalID], purchase)
	}

	result := make([]GoalProgress, len(progress))
	copy(result, progress)
	for i := range result {
		result[i].Investment = BuildInvestmentStats(result[i], byGoal[result[i].Goal.ID], usdToRub)
	}
	return result
}

func BuildInvestmentStats(progress GoalProgress, purchases []Purchase, usdToRub RatePoint) InvestmentStats {
	stats := InvestmentStats{
		PurchaseCount: len(purchases),
	}

	for _, purchase := range purchases {
		stats.TotalPurchasedCoins += purchase.AmountCoins
		stats.TotalInvestedUSD += purchase.AmountCoins*purchase.PriceUSD + purchase.FeeUSD
	}

	stats.CurrentValueUSD = stats.TotalPurchasedCoins * progress.Price.PriceUSD
	if usdToRub.Value > 0 {
		stats.CurrentValueRUB = stats.CurrentValueUSD * usdToRub.Value
	}
	if stats.TotalPurchasedCoins > 0 {
		stats.AverageEntryUSD = stats.TotalInvestedUSD / stats.TotalPurchasedCoins
	}
	if usdToRub.Value > 0 {
		stats.TotalInvestedRUB = stats.TotalInvestedUSD * usdToRub.Value
	}
	if stats.TotalInvestedUSD > 0 {
		stats.UnrealizedPnLUSD = stats.CurrentValueUSD - stats.TotalInvestedUSD
		stats.UnrealizedPnLRUB = stats.CurrentValueRUB - stats.TotalInvestedRUB
		stats.UnrealizedPnLPercent = signedPercent(stats.UnrealizedPnLUSD, stats.TotalInvestedUSD)
	}

	return stats
}

func boundedPercent(current, target float64) float64 {
	if target <= 0 {
		return 0
	}
	return math.Min((current/target)*100, 100)
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func signedPercent(delta, base float64) float64 {
	if base <= 0 {
		return 0
	}
	return (delta / base) * 100
}
