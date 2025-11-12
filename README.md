# URL Shortener (Go)

A minimal URL shortener written in Go to explore core concurrency concepts—goroutines, race conditions, synchronization—as well as testing and load testing workflows. The project keeps all logic in `main.go` and demonstrates good practices with supporting tests and benchmarks using Go’s tooling and Vegeta.

---

## Features at a Glance
- **Shorten URLs** via `POST /shorten` with JSON payloads.
- **Redirect** stored codes with `GET /{code}`.
- **Visit tracking** increments counters when redirects happen.
- **Statistics** endpoint `GET /stats/{code}` for visit counts.
- **Graceful shutdown** using `context.WithTimeout` for clean server termination.

---

## Concurrency & Goroutines
- Redirect handling (`redirectHandler`) launches a goroutine to increment visit counts.
- Goroutines are guarded by a `sync.RWMutex`—see the `Store` struct.
- Project demonstrates proper context usage to avoid goroutine leaks and ensures quick completion of async tasks.

### Avoiding Goroutine Leaks
- Fire-and-forget goroutines can leak if they never exit. We guard ours with the request context and keep work tiny.
- Tests such as `TestGoroutineLeak` and `TestGoroutineLeakWithConcurrency` check for runaway goroutines by comparing `runtime.NumGoroutine()` before and after heavy load.

---

## Race Conditions and Synchronization
- Maps in Go aren’t safe for concurrent writes. Initially a global map caused `concurrent map writes` panics.
- We now use a `Store` abstraction with `RWMutex` for safe concurrent read/write access.
- Run Go’s race detector: `go test -race ./...` to verify.

---

## Testing Strategy
- `main_test.go` covers:
  - Table-driven tests for `shortenHandler` to check multiple cases.
  - Concurrency tests for reads/writes and race detection.
  - Goroutine leak detection tests using runtime stats.
- Run all tests: `go test ./...`
- With race detector: `go test -race ./...`

---

## Load Testing with Vegeta
- A standalone suite lives in `loadtest/` with:
  - `run.sh` orchestrating POST/redirect/stats scenarios.
  - Automatic seeding of initial short codes.
  - Results saved under `loadtest/results/<timestamp>/` with text & JSON reports.
- Prerequisites: Go server running locally, `vegeta`, `curl`, `jq`, `base64` installed.
- Execute load tests: `./loadtest/run.sh`
- Customize via env vars, e.g. `POST_RATE=120 GET_DURATION=45s ./loadtest/run.sh`

---

## Quick Start
1. **Install Go** (1.20+ recommended)
2. **Run the server**
   ```bash
   go run ./main.go
   ```
3. **Shorten a URL**
   ```bash
   curl -X POST -H "Content-Type: application/json" \
     -d '{"url":"https://example.com"}' \
     http://localhost:8080/shorten
   ```
4. **Redirect** using the returned short code: `curl -v http://localhost:8080/<code>`

---

## Observability Checklist
- ✅ Goroutine leak checks (`TestGoroutineLeak*`).
- ✅ Race detector coverage (`go test -race`).
- ✅ Load profiles with Vegeta.
- ✅ Graceful shutdown (CTRL+C behaves politely).

Happy hacking! Tweak rates, add persistence, or extend the API—just keep an eye on those goroutines.
