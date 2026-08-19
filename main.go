package main

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"
)

//go:embed web/*
var webFiles embed.FS

func main() {
	port := getenv("PORT", "8080")
	dataPath := getenv("CRYPTO_GOALS_DATA", "data/goals.json")

	store, err := NewGoalStore(dataPath)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}

	priceService := NewPriceService(&http.Client{Timeout: 12 * time.Second})
	server := NewServer(store, priceService)

	staticFS, err := fs.Sub(webFiles, "web")
	if err != nil {
		log.Fatalf("init static files: %v", err)
	}

	mux := http.NewServeMux()
	server.RegisterRoutes(mux)
	mux.Handle("/", http.FileServer(http.FS(staticFS)))

	addr := ":" + port
	log.Printf("Crypto Goals Dashboard is running on http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server stopped: %v", err)
	}
}

func getenv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func appError(status int, format string, args ...any) error {
	return httpError{status: status, message: fmt.Sprintf(format, args...)}
}

type httpError struct {
	status  int
	message string
}

func (e httpError) Error() string {
	return e.message
}
