# Load Testing Suite

This directory contains a Vegeta-based load test harness for the URL shortener service.

## Prerequisites

- Server running locally at `http://localhost:8080`
- `vegeta` installed and available on the `PATH`
- `curl` and `jq` (used to seed redirect targets)

## Quick Start

```bash
./loadtest/run.sh
```

The script will:

1. Seed a handful of short URLs using the `/shorten` endpoint.
2. Generate Vegeta targets for POST, redirect, and stats requests.
3. Run three scenarios (write-heavy, read-heavy, stats) and store results under `loadtest/results/<timestamp>/`.
4. Produce both text and JSON summaries per scenario.

## Customising

You can override the default rate/duration per scenario:

```bash
POST_RATE=80 GET_RATE=150 ./loadtest/run.sh
```

See the script header for the full list of environment variables.
