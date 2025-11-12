package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

type Store struct {
	mu    sync.RWMutex
	urls  map[string]string
	count map[string]int
}

func generateCode() string {
	b := make([]byte, 6)
	rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)[:8]
}

// var urls = make(map[string]string)
var store = &Store{
	mu:    sync.RWMutex{},
	urls:  make(map[string]string),
	count: make(map[string]int),
}

func (s *Store) Save(short, long string) {
	s.mu.Lock()
	s.urls[short] = long
	s.mu.Unlock()
}

func (s *Store) Get(short string) (string, bool) {
	s.mu.RLock()
	url, ok := s.urls[short]
	s.mu.RUnlock()
	return url, ok
}

func (s *Store) Increment(short string) {
	s.mu.Lock()
	s.count[short]++
	s.mu.Unlock()
}

func shortenHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}

	var input struct {
		URL string `json:"url"`
	}
	json.NewDecoder(r.Body).Decode(&input)

	short := generateCode()
	store.Save(short, input.URL)
	// urls[short] = input.URL  // race condition can happen here
	resp := map[string]string{"short": "http://localhost:8080/" + short}
	json.NewEncoder(w).Encode(resp)
}

func redirectHandler(w http.ResponseWriter, r *http.Request) {
	short := r.URL.Path[1:] // remove /
	if short == "" {
		http.NotFound(w, r)
		return
	}

	ctx := context.Background()
	// go store.Increment(short) // ← LEAK: goroutine never stops if server shuts down but it is not a leak because it is a goroutine that is incrementing the count
    go func(ctx context.Context, key string) {
		select {
		case <-ctx.Done():
			return
		default:
			store.Increment(key)
		}
	}(ctx, short)
	// goroutine exits immediately when the request context is cancelled

	long, ok := store.Get(short)
	if !ok {
		http.NotFound(w, r)
		return
	}

	http.Redirect(w, r, long, http.StatusMovedPermanently)
}

func statsHandler(w http.ResponseWriter, r *http.Request) {
	short := r.URL.Path[7:] // "/stats/"
	if short == "" {
		http.NotFound(w, r)
		return
	}
	count := store.count[short]
	fmt.Fprintf(w, "Visits: %d", count)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/shorten", shortenHandler)
	mux.HandleFunc("/stats/", statsHandler)
	mux.HandleFunc("/", redirectHandler)

	mux.HandleFunc("/dummy", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "Redirect target — safe for load testing!")
	})
	
	srv := &http.Server{Addr: ":8080", Handler: mux}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		fmt.Println("Server on :8080")
		srv.ListenAndServe()
	}()

	<-stop
	fmt.Println("Shutting down...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
	fmt.Println("Bye!")
}
