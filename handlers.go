package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

type Server struct {
	store     *GoalStore
	prices    *PriceService
	history   *HistoryStore
	purchases *PurchaseStore
}

func NewServer(store *GoalStore, prices *PriceService, history *HistoryStore, purchases *PurchaseStore) *Server {
	return &Server{store: store, prices: prices, history: history, purchases: purchases}
}

func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/goals", s.handleListGoals)
	mux.HandleFunc("POST /api/goals", s.handleCreateGoal)
	mux.HandleFunc("PUT /api/goals/", s.handleUpdateGoal)
	mux.HandleFunc("DELETE /api/goals/", s.handleDeleteGoal)
	mux.HandleFunc("GET /api/dashboard", s.handleDashboard)
	mux.HandleFunc("GET /api/coins/search", s.handleSearchCoins)
	mux.HandleFunc("GET /api/history", s.handleHistory)
	mux.HandleFunc("GET /api/purchases", s.handleListPurchases)
	mux.HandleFunc("POST /api/purchases", s.handleCreatePurchase)
	mux.HandleFunc("PUT /api/purchases/", s.handleUpdatePurchase)
	mux.HandleFunc("DELETE /api/purchases/", s.handleDeletePurchase)
}

func (s *Server) handleListGoals(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.List())
}

func (s *Server) handleCreateGoal(w http.ResponseWriter, r *http.Request) {
	var goal Goal
	if err := json.NewDecoder(r.Body).Decode(&goal); err != nil {
		writeError(w, appError(400, "invalid JSON body"))
		return
	}

	created, err := s.store.Create(goal)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateGoal(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/goals/")
	if id == "" {
		writeError(w, appError(400, "goal id is required"))
		return
	}

	var goal Goal
	if err := json.NewDecoder(r.Body).Decode(&goal); err != nil {
		writeError(w, appError(400, "invalid JSON body"))
		return
	}

	updated, err := s.store.Update(id, goal)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteGoal(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/goals/")
	if id == "" {
		writeError(w, appError(400, "goal id is required"))
		return
	}
	if !s.store.Exists(id) {
		writeError(w, appError(404, "goal not found"))
		return
	}

	if err := s.purchases.DeleteByGoalID(id); err != nil {
		writeError(w, err)
		return
	}
	if err := s.store.Delete(id); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	goals := s.store.List()
	dashboard, err := s.prices.BuildDashboard(r.Context(), goals, time.Now().UTC())
	if err != nil {
		writeError(w, err)
		return
	}
	dashboard.Goals = AddInvestmentStats(dashboard.Goals, s.purchases.List(""), dashboard.USDToRUB)
	dashboard.Summary = BuildSummary(dashboard.Goals)
	if err := s.history.RecordDashboard(dashboard); err != nil {
		dashboard.Warnings = append(dashboard.Warnings, "history was not saved")
	}
	writeJSON(w, http.StatusOK, dashboard)
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	goalID := strings.TrimSpace(r.URL.Query().Get("goalId"))
	writeJSON(w, http.StatusOK, s.history.List(goalID))
}

func (s *Server) handleSearchCoins(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(query) < 2 {
		writeJSON(w, http.StatusOK, []CoinSearchResult{})
		return
	}

	results, err := s.prices.SearchCoins(r.Context(), query)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, results)
}

func (s *Server) handleListPurchases(w http.ResponseWriter, r *http.Request) {
	goalID := strings.TrimSpace(r.URL.Query().Get("goalId"))
	writeJSON(w, http.StatusOK, s.purchases.List(goalID))
}

func (s *Server) handleCreatePurchase(w http.ResponseWriter, r *http.Request) {
	var purchase Purchase
	if err := json.NewDecoder(r.Body).Decode(&purchase); err != nil {
		writeError(w, appError(400, "invalid JSON body"))
		return
	}
	if purchase.GoalID == "" || !s.store.Exists(purchase.GoalID) {
		writeError(w, appError(400, "known goal id is required"))
		return
	}

	created, err := s.purchases.Create(purchase)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdatePurchase(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/purchases/")
	if id == "" {
		writeError(w, appError(400, "purchase id is required"))
		return
	}

	var purchase Purchase
	if err := json.NewDecoder(r.Body).Decode(&purchase); err != nil {
		writeError(w, appError(400, "invalid JSON body"))
		return
	}
	if purchase.GoalID == "" || !s.store.Exists(purchase.GoalID) {
		writeError(w, appError(400, "known goal id is required"))
		return
	}

	updated, err := s.purchases.Update(id, purchase)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeletePurchase(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/purchases/")
	if id == "" {
		writeError(w, appError(400, "purchase id is required"))
		return
	}

	if err := s.purchases.Delete(id); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, err error) {
	var httpErr httpError
	if errors.As(err, &httpErr) {
		writeJSON(w, httpErr.status, map[string]string{"error": httpErr.message})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
}
