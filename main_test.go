package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// TestRaceCondition tests for race conditions in concurrent map writes
// Run with: go test -race -v
// This test should pass without race detector warnings if the Store is properly protected
func TestRaceCondition(t *testing.T) {
	// Reset the global store before each test
	store = &Store{mu: sync.RWMutex{}, urls: make(map[string]string)}

	const numGoroutines = 100
	const requestsPerGoroutine = 10

	var wg sync.WaitGroup
	wg.Add(numGoroutines)

	// Launch multiple goroutines that make concurrent requests
	for i := 0; i < numGoroutines; i++ {
		go func(id int) {
			defer wg.Done()
			for j := 0; j < requestsPerGoroutine; j++ {
				// Create a POST request
				body := map[string]string{
					"url": fmt.Sprintf("https://example.com/%d-%d", id, j),
				}
				jsonBody, _ := json.Marshal(body)

				req := httptest.NewRequest(http.MethodPost, "/shorten", bytes.NewBuffer(jsonBody))
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()

				// This will trigger concurrent writes to the store
				// With proper mutex protection, no race condition should occur
				shortenHandler(w, req)

				// Verify response
				if w.Code != http.StatusOK {
					t.Errorf("Expected status 200, got %d", w.Code)
				}
			}
		}(i)
	}

	// Wait for all goroutines to complete
	wg.Wait()

	// The race detector will report issues if there are concurrent map writes
	// If the Store is properly protected, no warnings should appear
	t.Logf("Completed %d concurrent requests", numGoroutines*requestsPerGoroutine)
}

// TestConcurrentReadsAndWrites tests both reads and writes concurrently
// This is useful if you add a redirect handler that reads from the store
func TestConcurrentReadsAndWrites(t *testing.T) {
	// Reset the global store before each test
	store = &Store{mu: sync.RWMutex{}, urls: make(map[string]string)}

	// First, add some test data
	store.Save("test-key-1", "https://example.com/test1")
	store.Save("test-key-2", "https://example.com/test2")
	store.Save("test-key-3", "https://example.com/test3")

	const numWriters = 50
	const numReaders = 50

	var wg sync.WaitGroup

	// Concurrent writes
	wg.Add(numWriters)
	for i := 0; i < numWriters; i++ {
		go func(id int) {
			defer wg.Done()
			body := map[string]string{
				"url": fmt.Sprintf("https://example.com/write/%d", id),
			}
			jsonBody, _ := json.Marshal(body)
			req := httptest.NewRequest(http.MethodPost, "/shorten", bytes.NewBuffer(jsonBody))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			shortenHandler(w, req)
		}(i)
	}

	// Concurrent reads (reading from the store using Get method)
	wg.Add(numReaders)
	for i := 0; i < numReaders; i++ {
		go func(id int) {
			defer wg.Done()
			// Read from the store (this should be safe with RWMutex)
			key := fmt.Sprintf("test-key-%d", (id%3)+1)
			_, _ = store.Get(key)
		}(i)
	}

	wg.Wait()
	t.Log("Completed concurrent reads and writes")
}

// TestBasicFunctionality tests that the handler works correctly in isolation
func TestBasicFunctionality(t *testing.T) {
	// Reset the global store before each test
	store = &Store{mu: sync.RWMutex{}, urls: make(map[string]string)}

	body := map[string]string{
		"url": "https://example.com",
	}
	jsonBody, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/shorten", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	shortenHandler(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response map[string]string
	if err := json.NewDecoder(w.Body).Decode(&response); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if response["short"] == "" {
		t.Error("Expected 'short' field in response")
	}
}
