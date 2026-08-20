package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type PurchaseStore struct {
	path      string
	mu        sync.RWMutex
	purchases []Purchase
}

func NewPurchaseStore(path string) (*PurchaseStore, error) {
	store := &PurchaseStore{path: path}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *PurchaseStore) List(goalID string) []Purchase {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]Purchase, 0, len(s.purchases))
	for _, purchase := range s.purchases {
		if goalID == "" || purchase.GoalID == goalID {
			result = append(result, purchase)
		}
	}
	return result
}

func (s *PurchaseStore) Create(purchase Purchase) (Purchase, error) {
	if err := validatePurchase(purchase); err != nil {
		return Purchase{}, err
	}

	now := time.Now().UTC()
	purchase.ID = newID()
	purchase.Ticker = normalizeTicker(purchase.Ticker)
	if purchase.PurchasedAt.IsZero() {
		purchase.PurchasedAt = now
	}
	purchase.CreatedAt = now
	purchase.UpdatedAt = now

	s.mu.Lock()
	defer s.mu.Unlock()

	s.purchases = append(s.purchases, purchase)
	if err := s.saveLocked(); err != nil {
		return Purchase{}, err
	}
	return purchase, nil
}

func (s *PurchaseStore) Update(id string, purchase Purchase) (Purchase, error) {
	if err := validatePurchase(purchase); err != nil {
		return Purchase{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.purchases {
		if s.purchases[i].ID == id {
			purchase.ID = id
			purchase.Ticker = normalizeTicker(purchase.Ticker)
			if purchase.PurchasedAt.IsZero() {
				purchase.PurchasedAt = s.purchases[i].PurchasedAt
			}
			purchase.CreatedAt = s.purchases[i].CreatedAt
			purchase.UpdatedAt = time.Now().UTC()
			s.purchases[i] = purchase
			if err := s.saveLocked(); err != nil {
				return Purchase{}, err
			}
			return purchase, nil
		}
	}

	return Purchase{}, appError(404, "purchase not found")
}

func (s *PurchaseStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.purchases {
		if s.purchases[i].ID == id {
			s.purchases = append(s.purchases[:i], s.purchases[i+1:]...)
			return s.saveLocked()
		}
	}

	return appError(404, "purchase not found")
}

func (s *PurchaseStore) DeleteByGoalID(goalID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	filtered := s.purchases[:0]
	for _, purchase := range s.purchases {
		if purchase.GoalID != goalID {
			filtered = append(filtered, purchase)
		}
	}
	if len(filtered) == len(s.purchases) {
		return nil
	}

	s.purchases = filtered
	return s.saveLocked()
}

func (s *PurchaseStore) load() error {
	file, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.purchases = []Purchase{}
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()

	if err := json.NewDecoder(file).Decode(&s.purchases); err != nil {
		return err
	}
	return nil
}

func (s *PurchaseStore) saveLocked() error {
	tmp := s.path + ".tmp"

	file, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(s.purchases); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}

	return os.Rename(tmp, s.path)
}

func validatePurchase(purchase Purchase) error {
	if purchase.GoalID == "" {
		return appError(400, "goal id is required")
	}
	if normalizeTicker(purchase.Ticker) == "" {
		return appError(400, "ticker is required")
	}
	if purchase.AmountCoins <= 0 {
		return appError(400, "purchase amount must be greater than zero")
	}
	if purchase.PriceUSD <= 0 {
		return appError(400, "purchase price must be greater than zero")
	}
	if purchase.FeeUSD < 0 {
		return appError(400, "purchase fee cannot be negative")
	}
	return nil
}
