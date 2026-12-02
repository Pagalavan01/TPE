# Transaction Processing Engine

A Go backend service that simulates a simplified payment switch authorization engine with thread-safe in-memory storage, SHA-256 PIN verification, atomic balance updates, and IST transaction logging.

## Implemented Features

- **HTTP Health Check (`GET /health`):** Service readiness endpoint returning JSON status.
- **Transaction Authorization (`POST /api/transaction`):** Supports `withdraw` and `topup` operations with card existence, `ACTIVE`/`BLOCKED` status, constant-time SHA-256 PIN verification, positive `int64` amount checks, balance sufficiency, and `int64` overflow protection.
- **Atomic Balance & Logging Consistency:** Uses a single `sync.RWMutex`-guarded `MemoryStore` so balance updates and transaction history writes execute atomically under concurrent load.
- **Transaction Logging & IST Timestamps:** Generates unique `TXN-*` IDs using `crypto/rand` and records both `SUCCESS` and `FAILED` transactions (with `failureReason` for failed attempts) in `Asia/Kolkata` (`+05:30`) RFC3339 format.
- **Balance Inquiry (`GET /api/card/balance/{cardNumber}`):** Returns current card balance in `INR` without exposing `PINHash` or cardholder details.
- **Transaction History (`GET /api/card/transactions/{cardNumber}`):** Returns all logged transactions for a card in reverse chronological order (newest first).

## Technology Stack

- **Language:** Go (`go 1.27.4`)
- **HTTP Server & Routing:** Go standard library (`net/http`)
- **JSON Serialization:** Go standard library (`encoding/json`)
- **Security & IDs:** Go standard library (`crypto/sha256`, `crypto/subtle`, `crypto/rand`)
- **Storage:** In-memory Go maps protected by `sync.RWMutex` (no external database)
- **Dependencies:** Zero third-party libraries

## Prerequisites

- [Go](https://go.dev/dl/) `1.27.4` or later (required by [go.mod](./go.mod))
- `curl` or [Postman](https://www.postman.com/) for manual API testing

Verify Go is installed:

```bash
go version
```

## Installation and Setup

1. Clone the repository and navigate to the project root:

   ```bash
   git clone https://github.com/Pagalavan01/TPE.git
   cd TPE
   ```

2. Build all packages:

   ```bash
   go build ./...
   ```

## Running the Application

Start the HTTP server (listens on port `8080` and seeds two sample cards into memory):

```bash
go run .
```

Quick health check:

```bash
curl -i http://localhost:8080/health
```

## Running Tests & Static Analysis

```bash
go vet ./...
go test -v ./...
```

## Documentation

- [Architecture](./Docs/ARCHITECTURE.md) — Package layout, request flow, concurrency, security, and IST timestamp design
- [API Documentation](./Docs/API_DOCUMENTATION.md) — Endpoint specifications, response codes, seeded test cards, and `curl` examples
- [Testing Guide](./Docs/TESTING.md) — Test suite coverage, Postman setup, concurrency checks, and expected outcomes
- [Postman Collection](./Docs/TPE.postman_collection.json) — Importable Postman v2.1 collection for all endpoints
