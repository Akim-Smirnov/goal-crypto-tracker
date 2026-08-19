package main

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const minSnapshotInterval = 6 * time.Hour

type HistoryStore struct {
	path      string
	mu        sync.RWMutex
	snapshots []ProgressSnapshot
}

func NewHistoryStore(path string) (*HistoryStore, error) {
	store := &HistoryStore{path: path}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *HistoryStore) List(goalID string) []ProgressSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]ProgressSnapshot, 0, len(s.snapshots))
	for _, snapshot := range s.snapshots {
		if goalID == "" || snapshot.GoalID == goalID {
			result = append(result, snapshot)
		}
	}
	return result
}

func (s *HistoryStore) RecordDashboard(dashboard DashboardResponse) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	changed := false
	for _, item := range dashboard.Goals {
		if item.Goal.ID == "" || item.Price.PriceUSD <= 0 {
			continue
		}

		snapshot := progressToSnapshot(item, dashboard.UpdatedAt)
		if s.shouldRecordLocked(snapshot) {
			s.snapshots = append(s.snapshots, snapshot)
			changed = true
		}
	}

	if !changed {
		return nil
	}
	return s.saveLocked()
}

func (s *HistoryStore) shouldRecordLocked(snapshot ProgressSnapshot) bool {
	var last *ProgressSnapshot
	for i := range s.snapshots {
		if s.snapshots[i].GoalID == snapshot.GoalID {
			last = &s.snapshots[i]
		}
	}
	if last == nil {
		return true
	}

	if !nearlyEqual(last.CurrentCoins, snapshot.CurrentCoins) ||
		!nearlyEqual(last.TargetCoins, snapshot.TargetCoins) ||
		!nearlyEqual(last.ProgressPercent, snapshot.ProgressPercent) {
		return true
	}

	return snapshot.CreatedAt.Sub(last.CreatedAt) >= minSnapshotInterval
}

func (s *HistoryStore) load() error {
	file, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.snapshots = []ProgressSnapshot{}
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()

	if err := json.NewDecoder(file).Decode(&s.snapshots); err != nil {
		return err
	}
	return nil
}

func (s *HistoryStore) saveLocked() error {
	tmp := s.path + ".tmp"

	file, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(s.snapshots); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}

	return os.Rename(tmp, s.path)
}

func progressToSnapshot(item GoalProgress, createdAt time.Time) ProgressSnapshot {
	return ProgressSnapshot{
		ID:              newID(),
		GoalID:          item.Goal.ID,
		Ticker:          item.Goal.Ticker,
		PriceSource:     item.Price.Source,
		PriceUSD:        item.Price.PriceUSD,
		CurrentCoins:    item.CurrentCoins,
		TargetCoins:     item.TargetCoins,
		CurrentUSD:      item.CurrentUSD,
		CurrentRUB:      item.CurrentRUB,
		RemainingUSD:    item.RemainingUSD,
		RemainingRUB:    item.RemainingRUB,
		ProgressPercent: item.ProgressPercent,
		CreatedAt:       createdAt,
	}
}

func nearlyEqual(left, right float64) bool {
	return math.Abs(left-right) < 0.0000001
}
