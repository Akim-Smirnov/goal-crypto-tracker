package main

import "testing"

func TestPurchaseStoreCreateListUpdateDelete(t *testing.T) {
	store, err := NewPurchaseStore(t.TempDir() + "/purchases.json")
	if err != nil {
		t.Fatalf("NewPurchaseStore: %v", err)
	}

	created, err := store.Create(Purchase{
		GoalID:      "goal-1",
		Ticker:      "mnt",
		AmountCoins: 100,
		PriceUSD:    0.5,
		FeeUSD:      1,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ID == "" {
		t.Fatal("expected generated id")
	}
	if created.Ticker != "MNT" {
		t.Fatalf("ticker = %q, want MNT", created.Ticker)
	}

	items := store.List("goal-1")
	if len(items) != 1 {
		t.Fatalf("list length = %d, want 1", len(items))
	}

	updated, err := store.Update(created.ID, Purchase{
		GoalID:      "goal-1",
		Ticker:      "MNT",
		AmountCoins: 120,
		PriceUSD:    0.45,
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.AmountCoins != 120 {
		t.Fatalf("amount = %f, want 120", updated.AmountCoins)
	}

	if err := store.Delete(created.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got := len(store.List("goal-1")); got != 0 {
		t.Fatalf("list length after delete = %d, want 0", got)
	}
}

func TestPurchaseStoreDeleteByGoalID(t *testing.T) {
	store, err := NewPurchaseStore(t.TempDir() + "/purchases.json")
	if err != nil {
		t.Fatalf("NewPurchaseStore: %v", err)
	}

	first, err := store.Create(Purchase{GoalID: "goal-1", Ticker: "MNT", AmountCoins: 100, PriceUSD: 0.5})
	if err != nil {
		t.Fatalf("Create first: %v", err)
	}
	second, err := store.Create(Purchase{GoalID: "goal-2", Ticker: "BTC", AmountCoins: 0.1, PriceUSD: 100000})
	if err != nil {
		t.Fatalf("Create second: %v", err)
	}

	if err := store.DeleteByGoalID(first.GoalID); err != nil {
		t.Fatalf("DeleteByGoalID: %v", err)
	}
	if got := len(store.List(first.GoalID)); got != 0 {
		t.Fatalf("deleted goal purchases = %d, want 0", got)
	}
	remaining := store.List(second.GoalID)
	if len(remaining) != 1 {
		t.Fatalf("remaining purchases = %d, want 1", len(remaining))
	}
	if remaining[0].ID != second.ID {
		t.Fatalf("remaining id = %q, want %q", remaining[0].ID, second.ID)
	}
}

func TestBuildInvestmentStats(t *testing.T) {
	progress := GoalProgress{
		Price: PricePoint{PriceUSD: 2},
	}
	purchases := []Purchase{
		{AmountCoins: 100, PriceUSD: 1, FeeUSD: 2},
		{AmountCoins: 50, PriceUSD: 2, FeeUSD: 3},
	}

	stats := BuildInvestmentStats(progress, purchases, RatePoint{Value: 90})

	assertClose(t, stats.TotalPurchasedCoins, 150)
	assertClose(t, stats.TotalInvestedUSD, 205)
	assertClose(t, stats.AverageEntryUSD, 205.0/150.0)
	assertClose(t, stats.UnrealizedPnLUSD, 95)
	assertClose(t, stats.UnrealizedPnLRUB, 8550)
	assertClose(t, stats.UnrealizedPnLPercent, 46.34146341463415)
	if stats.PurchaseCount != 2 {
		t.Fatalf("purchase count = %d, want 2", stats.PurchaseCount)
	}
}
