package main

import (
	"testing"
	"time"
)

func TestHistoryStoreAvoidsImmediateDuplicates(t *testing.T) {
	store, err := NewHistoryStore(t.TempDir() + "/history.json")
	if err != nil {
		t.Fatalf("NewHistoryStore: %v", err)
	}

	dashboard := historyTestDashboard(24, time.Now().UTC())
	if err := store.RecordDashboard(dashboard); err != nil {
		t.Fatalf("RecordDashboard first: %v", err)
	}
	if err := store.RecordDashboard(dashboard); err != nil {
		t.Fatalf("RecordDashboard second: %v", err)
	}

	snapshots := store.List("")
	if len(snapshots) != 1 {
		t.Fatalf("snapshots length = %d, want 1", len(snapshots))
	}
}

func TestHistoryStoreRecordsChangedProgress(t *testing.T) {
	store, err := NewHistoryStore(t.TempDir() + "/history.json")
	if err != nil {
		t.Fatalf("NewHistoryStore: %v", err)
	}

	now := time.Now().UTC()
	if err := store.RecordDashboard(historyTestDashboard(24, now)); err != nil {
		t.Fatalf("RecordDashboard first: %v", err)
	}
	if err := store.RecordDashboard(historyTestDashboard(30, now.Add(time.Minute))); err != nil {
		t.Fatalf("RecordDashboard changed: %v", err)
	}

	snapshots := store.List("goal-1")
	if len(snapshots) != 2 {
		t.Fatalf("snapshots length = %d, want 2", len(snapshots))
	}
}

func TestHistoryStoreRecordsAfterInterval(t *testing.T) {
	store, err := NewHistoryStore(t.TempDir() + "/history.json")
	if err != nil {
		t.Fatalf("NewHistoryStore: %v", err)
	}

	now := time.Now().UTC()
	if err := store.RecordDashboard(historyTestDashboard(24, now)); err != nil {
		t.Fatalf("RecordDashboard first: %v", err)
	}
	if err := store.RecordDashboard(historyTestDashboard(24, now.Add(minSnapshotInterval))); err != nil {
		t.Fatalf("RecordDashboard interval: %v", err)
	}

	snapshots := store.List("")
	if len(snapshots) != 2 {
		t.Fatalf("snapshots length = %d, want 2", len(snapshots))
	}
}

func historyTestDashboard(progress float64, updatedAt time.Time) DashboardResponse {
	return DashboardResponse{
		UpdatedAt: updatedAt,
		Goals: []GoalProgress{
			{
				Goal: Goal{
					ID:     "goal-1",
					Ticker: "MNT",
				},
				Price: PricePoint{
					Source:   "CoinGecko",
					PriceUSD: 0.5,
				},
				CurrentCoins:    progress * 100,
				TargetCoins:     10000,
				CurrentUSD:      progress * 50,
				RemainingUSD:    5000 - progress*50,
				ProgressPercent: progress,
			},
		},
	}
}
