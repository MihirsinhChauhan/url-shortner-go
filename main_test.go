package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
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

// TestShortenHandlerTableDriven provides coverage for multiple request variants.
func TestShortenHandlerTableDriven(t *testing.T) {
	tests := []struct {
		name        string
		method      string
		body        string
		contentType string
		wantStatus  int
		wantStored  string
		wantShort   bool
	}{
		{
			name:        "valid request",
			method:      http.MethodPost,
			body:        `{"url":"https://example.com/path"}`,
			contentType: "application/json",
			wantStatus:  http.StatusOK,
			wantStored:  "https://example.com/path",
			wantShort:   true,
		},
		{
			name:        "wrong method",
			method:      http.MethodGet,
			body:        "",
			contentType: "",
			wantStatus:  http.StatusMethodNotAllowed,
			wantStored:  "",
			wantShort:   false,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			store = &Store{
				mu:    sync.RWMutex{},
				urls:  make(map[string]string),
				count: make(map[string]int),
			}

			var req *http.Request
			if tc.body != "" {
				req = httptest.NewRequest(tc.method, "/shorten", strings.NewReader(tc.body))
			} else {
				req = httptest.NewRequest(tc.method, "/shorten", nil)
			}

			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}

			rec := httptest.NewRecorder()
			shortenHandler(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, rec.Code)
			}

			if !tc.wantShort {
				return
			}

			var resp map[string]string
			if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
				t.Fatalf("failed decoding response: %v", err)
			}

			shortURL, ok := resp["short"]
			if !ok || shortURL == "" {
				t.Fatalf("expected short URL in response, got %v", resp)
			}

			if !strings.HasPrefix(shortURL, "http://localhost:8080/") {
				t.Fatalf("unexpected short URL format: %s", shortURL)
			}

			code := strings.TrimPrefix(shortURL, "http://localhost:8080/")
			gotURL, ok := store.Get(code)
			if !ok {
				t.Fatalf("expected code %q saved in store", code)
			}

			if gotURL != tc.wantStored {
				t.Fatalf("expected stored URL %q, got %q", tc.wantStored, gotURL)
			}
		})
	}
}

// TestGoroutineLeak tests for goroutine leaks in the handlers
// This test detects if goroutines are spawned but not properly cleaned up
func TestGoroutineLeak(t *testing.T) {
	// Reset the global store before each test
	store = &Store{
		mu:    sync.RWMutex{},
		urls:  make(map[string]string),
		count: make(map[string]int),
	}

	// Add a test URL for redirect testing
	testShort := "test123"
	store.Save(testShort, "https://example.com")

	// Force GC to clean up any previous goroutines
	runtime.GC()
	time.Sleep(50 * time.Millisecond)

	// Count goroutines before
	goroutinesBefore := runtime.NumGoroutine()
	t.Logf("Goroutines before: %d", goroutinesBefore)

	// Make multiple requests that might spawn goroutines
	const numRequests = 100
	for i := 0; i < numRequests; i++ {
		req := httptest.NewRequest(http.MethodGet, "/"+testShort, nil)
		w := httptest.NewRecorder()
		redirectHandler(w, req)
	}

	// Wait a bit for goroutines to complete (if they're supposed to)
	// If there's a leak, they won't complete
	time.Sleep(200 * time.Millisecond)

	// Force GC again
	runtime.GC()
	time.Sleep(50 * time.Millisecond)

	// Count goroutines after
	goroutinesAfter := runtime.NumGoroutine()
	t.Logf("Goroutines after: %d", goroutinesAfter)

	// Allow some overhead for test infrastructure, but check for significant leaks
	// Typically, we expect at most 1-2 extra goroutines (test framework overhead)
	// If there are many more, it indicates a leak
	leaked := goroutinesAfter - goroutinesBefore
	if leaked > 5 {
		t.Errorf("Potential goroutine leak detected: %d goroutines leaked (before: %d, after: %d)",
			leaked, goroutinesBefore, goroutinesAfter)
	} else {
		t.Logf("No significant goroutine leak detected (delta: %d)", leaked)
	}
}

// TestGoroutineLeakWithConcurrency tests for goroutine leaks under concurrent load
func TestGoroutineLeakWithConcurrency(t *testing.T) {
	// Reset the global store before each test
	store = &Store{
		mu:    sync.RWMutex{},
		urls:  make(map[string]string),
		count: make(map[string]int),
	}

	// Add test URLs
	testShorts := []string{"test1", "test2", "test3"}
	for _, short := range testShorts {
		store.Save(short, "https://example.com/"+short)
	}

	// Force GC to clean up any previous goroutines
	runtime.GC()
	time.Sleep(50 * time.Millisecond)

	// Count goroutines before
	goroutinesBefore := runtime.NumGoroutine()
	t.Logf("Goroutines before: %d", goroutinesBefore)

	// Make concurrent requests that spawn goroutines
	const numGoroutines = 50
	var wg sync.WaitGroup
	wg.Add(numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		go func(id int) {
			defer wg.Done()
			// Make multiple requests per goroutine
			for j := 0; j < 10; j++ {
				short := testShorts[id%len(testShorts)]
				req := httptest.NewRequest(http.MethodGet, "/"+short, nil)
				w := httptest.NewRecorder()
				redirectHandler(w, req)
			}
		}(i)
	}

	// Wait for all requests to be made
	wg.Wait()

	// Wait for spawned goroutines to complete (if they're supposed to)
	time.Sleep(500 * time.Millisecond)

	// Force GC
	runtime.GC()
	time.Sleep(100 * time.Millisecond)

	// Count goroutines after
	goroutinesAfter := runtime.NumGoroutine()
	t.Logf("Goroutines after: %d", goroutinesAfter)

	// Check for leaks
	leaked := goroutinesAfter - goroutinesBefore
	if leaked > 10 {
		t.Errorf("Significant goroutine leak detected under concurrent load: %d goroutines leaked (before: %d, after: %d)",
			leaked, goroutinesBefore, goroutinesAfter)
	} else {
		t.Logf("No significant goroutine leak detected under concurrent load (delta: %d)", leaked)
	}
}
