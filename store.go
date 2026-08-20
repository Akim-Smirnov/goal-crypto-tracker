package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type GoalStore struct {
	path  string
	mu    sync.RWMutex
	goals []Goal
}

func NewGoalStore(path string) (*GoalStore, error) {
	store := &GoalStore{path: path}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *GoalStore) List() []Goal {
	s.mu.RLock()
	defer s.mu.RUnlock()

	goals := make([]Goal, len(s.goals))
	copy(goals, s.goals)
	return goals
}

func (s *GoalStore) Exists(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, goal := range s.goals {
		if goal.ID == id {
			return true
		}
	}
	return false
}

func (s *GoalStore) Create(goal Goal) (Goal, error) {
	if err := validateGoal(goal); err != nil {
		return Goal{}, err
	}

	now := time.Now().UTC()
	goal.ID = newID()
	goal.Ticker = normalizeTicker(goal.Ticker)
	goal.CoinGeckoID = normalizeCoinID(goal.CoinGeckoID)
	goal.CoinPaprikaID = normalizeCoinID(goal.CoinPaprikaID)
	goal.MarketSymbol = normalizeMarketSymbol(goal.MarketSymbol, goal.Ticker)
	goal.CreatedAt = now
	goal.UpdatedAt = now

	s.mu.Lock()
	defer s.mu.Unlock()

	s.goals = append(s.goals, goal)
	if err := s.saveLocked(); err != nil {
		return Goal{}, err
	}
	return goal, nil
}

func (s *GoalStore) Update(id string, goal Goal) (Goal, error) {
	if err := validateGoal(goal); err != nil {
		return Goal{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.goals {
		if s.goals[i].ID == id {
			goal.ID = id
			goal.Ticker = normalizeTicker(goal.Ticker)
			goal.CoinGeckoID = normalizeCoinID(goal.CoinGeckoID)
			goal.CoinPaprikaID = normalizeCoinID(goal.CoinPaprikaID)
			goal.MarketSymbol = normalizeMarketSymbol(goal.MarketSymbol, goal.Ticker)
			goal.CreatedAt = s.goals[i].CreatedAt
			goal.UpdatedAt = time.Now().UTC()
			s.goals[i] = goal
			if err := s.saveLocked(); err != nil {
				return Goal{}, err
			}
			return goal, nil
		}
	}

	return Goal{}, appError(404, "goal not found")
}

func (s *GoalStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.goals {
		if s.goals[i].ID == id {
			s.goals = append(s.goals[:i], s.goals[i+1:]...)
			return s.saveLocked()
		}
	}

	return appError(404, "goal not found")
}

func (s *GoalStore) load() error {
	file, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.goals = []Goal{}
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()

	var goals []Goal
	if err := json.NewDecoder(file).Decode(&goals); err != nil {
		return err
	}
	s.goals = goals
	return nil
}

func (s *GoalStore) saveLocked() error {
	tmp := s.path + ".tmp"

	file, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(s.goals); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}

	return os.Rename(tmp, s.path)
}

func validateGoal(goal Goal) error {
	if normalizeTicker(goal.Ticker) == "" {
		return appError(400, "ticker is required")
	}
	if goal.TargetType != TargetTypeCoinAmount && goal.TargetType != TargetTypeMoneyAmount {
		return appError(400, "unsupported target type")
	}
	if goal.TargetAmount <= 0 {
		return appError(400, "target amount must be greater than zero")
	}
	if goal.CurrentAmount < 0 {
		return appError(400, "current amount cannot be negative")
	}
	return nil
}

func normalizeTicker(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

func normalizeCoinID(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func normalizeMarketSymbol(value string, ticker string) string {
	symbol := strings.ToUpper(strings.TrimSpace(value))
	if symbol == "" {
		base := normalizeTicker(ticker)
		if base != "" {
			return base + "-USDT"
		}
	}
	return symbol
}

func newID() string {
	var bytes [8]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return strings.ReplaceAll(time.Now().UTC().Format("20060102150405.000000000"), ".", "")
	}
	return hex.EncodeToString(bytes[:])
}
