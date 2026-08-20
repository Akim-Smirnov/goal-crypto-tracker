package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoalStoreCreateListUpdateDelete(t *testing.T) {
	store, err := NewGoalStore(filepath.Join(t.TempDir(), "goals.json"))
	if err != nil {
		t.Fatalf("NewGoalStore: %v", err)
	}

	created, err := store.Create(Goal{
		Ticker:        " mnt ",
		Name:          "Mantle",
		CoinGeckoID:   " Mantle ",
		CoinPaprikaID: " MNT-Mantle ",
		TargetType:    TargetTypeCoinAmount,
		TargetAmount:  10000,
		CurrentAmount: 2400,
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
	if created.CoinGeckoID != "mantle" {
		t.Fatalf("coin gecko id = %q, want mantle", created.CoinGeckoID)
	}
	if created.CoinPaprikaID != "mnt-mantle" {
		t.Fatalf("coin paprika id = %q, want mnt-mantle", created.CoinPaprikaID)
	}
	if created.MarketSymbol != "MNT-USDT" {
		t.Fatalf("market symbol = %q, want MNT-USDT", created.MarketSymbol)
	}
	if !store.Exists(created.ID) {
		t.Fatal("expected created goal to exist")
	}

	items := store.List()
	if len(items) != 1 {
		t.Fatalf("list length = %d, want 1", len(items))
	}
	items[0].Ticker = "BROKEN"
	if store.List()[0].Ticker != "MNT" {
		t.Fatal("List returned mutable internal slice")
	}

	updated, err := store.Update(created.ID, Goal{
		Ticker:        "mnt",
		Name:          "Mantle updated",
		MarketSymbol:  "mnt-usdt",
		TargetType:    TargetTypeMoneyAmount,
		TargetAmount:  5000,
		CurrentAmount: 3000,
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.ID != created.ID {
		t.Fatalf("updated id = %q, want %q", updated.ID, created.ID)
	}
	if updated.CreatedAt != created.CreatedAt {
		t.Fatal("expected CreatedAt to be preserved")
	}
	if !updated.UpdatedAt.After(created.UpdatedAt) && !updated.UpdatedAt.Equal(created.UpdatedAt) {
		t.Fatal("expected UpdatedAt to be set")
	}
	if updated.MarketSymbol != "MNT-USDT" {
		t.Fatalf("updated market symbol = %q, want MNT-USDT", updated.MarketSymbol)
	}

	if err := store.Delete(created.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if store.Exists(created.ID) {
		t.Fatal("expected deleted goal to stop existing")
	}
	if got := len(store.List()); got != 0 {
		t.Fatalf("list length after delete = %d, want 0", got)
	}
}

func TestGoalStoreValidation(t *testing.T) {
	store, err := NewGoalStore(filepath.Join(t.TempDir(), "goals.json"))
	if err != nil {
		t.Fatalf("NewGoalStore: %v", err)
	}

	tests := []struct {
		name string
		goal Goal
	}{
		{
			name: "missing ticker",
			goal: Goal{TargetType: TargetTypeCoinAmount, TargetAmount: 1},
		},
		{
			name: "unsupported target type",
			goal: Goal{Ticker: "MNT", TargetType: "rub_amount", TargetAmount: 1},
		},
		{
			name: "zero target",
			goal: Goal{Ticker: "MNT", TargetType: TargetTypeCoinAmount},
		},
		{
			name: "negative current amount",
			goal: Goal{Ticker: "MNT", TargetType: TargetTypeCoinAmount, TargetAmount: 1, CurrentAmount: -1},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := store.Create(test.goal); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestGoalStoreUpdateAndDeleteMissingGoal(t *testing.T) {
	store, err := NewGoalStore(filepath.Join(t.TempDir(), "goals.json"))
	if err != nil {
		t.Fatalf("NewGoalStore: %v", err)
	}

	goal := Goal{
		Ticker:       "MNT",
		TargetType:   TargetTypeCoinAmount,
		TargetAmount: 100,
	}
	if _, err := store.Update("missing", goal); err == nil {
		t.Fatal("expected update error for missing goal")
	}
	if err := store.Delete("missing"); err == nil {
		t.Fatal("expected delete error for missing goal")
	}
}

func TestGoalStoreLoadsExistingGoals(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "goals.json")
	if err := os.WriteFile(path, []byte(`[{"id":"goal-1","ticker":"MNT","targetType":"coin_amount","targetAmount":100}]`), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	store, err := NewGoalStore(path)
	if err != nil {
		t.Fatalf("NewGoalStore: %v", err)
	}
	if got := len(store.List()); got != 1 {
		t.Fatalf("loaded goals = %d, want 1", got)
	}
	if !store.Exists("goal-1") {
		t.Fatal("expected loaded goal to exist")
	}
}

func TestGoalStoreRejectsBrokenJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "goals.json")
	if err := os.WriteFile(path, []byte(`{"broken"`), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	_, err := NewGoalStore(path)
	if err == nil {
		t.Fatal("expected broken JSON error")
	}
	if !strings.Contains(err.Error(), "unexpected EOF") {
		t.Fatalf("error = %q, want JSON parse error", err.Error())
	}
}
