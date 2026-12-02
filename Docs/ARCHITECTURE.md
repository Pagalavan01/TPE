# Architecture — Transaction Processing Engine

This document describes the architecture, package responsibilities, data flow, and concurrency controls of the Transaction Processing Engine based on the implemented Go codebase.

## Overview

The application is a single-binary Go HTTP service built exclusively with the Go standard library (`net/http`, `encoding/json`, `crypto/sha256`, `crypto/subtle`, `crypto/rand`, `sync`, `time`, `time/tzdata`). It uses a layered architecture (`handlers` → `services` → `storage`) backed by a single shared thread-safe in-memory store.

## Directory and File Structure

```text
TPE/
├── main.go                       # Application entrypoint, store seeding, route wiring, HTTP server
├── main_test.go                  # Unit tests for GET /health
├── go.mod                        # Go module definition (transaction-processing-engine, go 1.27.4)
├── models/
│   ├── card.go                   # Card struct and ACTIVE / BLOCKED status constants
│   └── transaction.go            # Transaction struct, type constants (withdraw/topup), status constants
├── storage/
│   ├── memory.go                 # MemoryStore with sync.RWMutex for cards & transactions
│   ├── memory_test.go            # Storage CRUD, immutability, concurrency, and history tests
│   └── seed.go                   # Default development/testing card fixtures
├── services/
│   ├── transaction.go            # Authorization validation sequence, response codes, atomic logging
│   ├── transaction_test.go       # Transaction validation and concurrency tests
│   ├── card.go                   # Balance retrieval and transaction history service methods
│   └── card_test.go              # Transaction logging, IST ordering, and inquiry tests
├── handlers/
│   ├── transaction.go            # HTTP handler for POST /api/transaction and JSON helpers
│   ├── transaction_test.go       # httptest cases for /api/transaction
│   ├── card.go                   # HTTP handlers for balance and transaction history endpoints
│   └── card_test.go              # httptest cases for /api/card/* endpoints
├── utils/
│   ├── security.go               # SHA-256 PIN hashing and constant-time verification
│   ├── security_test.go          # PIN hashing and verification tests
│   ├── transaction.go            # Crypto-random TXN-* ID generator and Asia/Kolkata IST helpers
│   └── transaction_test.go       # ID uniqueness and IST offset tests
└── Docs/
    ├── ARCHITECTURE.md           # System architecture and internal design
    ├── API_DOCUMENTATION.md      # REST API contract and cURL examples
    ├── TESTING.md                # Automated test suite, Postman setup, and test scenarios
    └── TPE.postman_collection.json # Postman collection organized by endpoint group
```

## Package Responsibilities

- **`main`**: Initializes a single `storage.MemoryStore`, seeds sample cards via `storage.SeedSampleCards`, instantiates `services.TransactionService`, wires `handlers.TransactionHandler` and `handlers.CardHandler`, registers routes on `http.NewServeMux()`, and serves HTTP on `:8080` with `ReadHeaderTimeout: 5 * time.Second`.
- **`models`**: Defines domain structs (`Card`, `Transaction`) and constants (`CardStatusActive`, `CardStatusBlocked`, `TransactionTypeWithdraw`, `TransactionTypeTopup`, `TransactionStatusSuccess`, `TransactionStatusFailed`). `Card` stores only `PINHash` (never a plaintext PIN).
- **`storage`**: Owns the in-memory `cards` map and `transactions` map inside `MemoryStore`, enforcing thread safety and value-copy encapsulation. `seed.go` keeps sample fixtures separate from storage mechanics.
- **`services`**: Implements the `CardStore` interface contract, transaction authorization pipeline, balance/overflow rules, response code mapping, balance queries (`GetBalance`), and history formatting (`GetTransactionHistory`).
- **`handlers`**: Parses and validates HTTP methods, path parameters, request body size (`1 MiB` limit), JSON decoding, and required fields; maps service response codes to HTTP status codes; and ensures sensitive fields (`PINHash`, raw internal errors) are never serialized.
- **`utils`**: Provides SHA-256 PIN hashing (`HashPIN`), constant-time PIN comparison (`VerifyPIN`), cryptographic transaction ID generation (`GenerateTransactionID`), and IST timezone loading (`LoadISTLocation`, `NowIST`).

## Request Processing Flow

```text
HTTP Request
   │
   ▼
net/http ServeMux (main.go)
   │
   ├── GET  /health                               ──► healthHandler
   ├── POST /api/transaction                      ──► TransactionHandler.HandleTransaction
   ├── GET  /api/card/balance/{cardNumber}        ──► CardHandler.HandleBalance
   └── GET  /api/card/transactions/{cardNumber}   ──► CardHandler.HandleTransactionHistory
          │
          ▼
     TransactionService (services/)
          │
          ▼
     MemoryStore (storage/memory.go, sync.RWMutex)
          │
          ▼
     JSON HTTP Response (Content-Type: application/json)
```

### Handler → Service → Storage Interaction

1. **Handlers** check the HTTP method (`405 Method Not Allowed` otherwise), decode/validate input (`transactionHTTPRequest` with `Amount *int64` to distinguish missing `amount` from `0`, or alphanumeric path validation for `{cardNumber}`), and call `TransactionService`.
2. **Services** generate the transaction ID and IST timestamp upfront, then invoke `MemoryStore.UpdateCardWithTransaction` (for writes) or `GetCard` / `GetTransactionsByCard` (for reads).
3. **Storage** executes the read-validate-modify-log callback inside a single exclusive write lock (`UpdateCardWithTransaction`) or reads value copies under a shared read lock (`GetCard`, `GetTransactionsByCard`).

## In-Memory Storage Design

`MemoryStore` ([storage/memory.go](../storage/memory.go)) encapsulates:

- `mu sync.RWMutex` — Single lock protecting both `cards` and `transactions`. Using one lock eliminates lock-ordering deadlocks.
- `cards map[string]models.Card` — Keyed by `cardNumber`. Cards are passed and returned by value so callers cannot mutate internal map entries or bypass the mutex.
- `transactions map[string][]models.Transaction` — Keyed by `cardNumber`. `GetTransactionsByCard` returns a freshly allocated slice sorted newest-first (`Timestamp.After` with reverse insertion order preserved for ties), or an empty non-nil slice `[]models.Transaction{}` when a valid card has no transactions.

## Transaction Processing & Concurrency Handling

1. Before acquiring the storage lock, `TransactionService.ProcessTransaction` generates a unique transaction ID (`TXN-...`) and IST timestamp (`NowIST()`). If either fails, the request aborts immediately before touching any card balance.
2. `MemoryStore.UpdateCardWithTransaction` acquires `s.mu.Lock()`, looks up `s.cards[cardNumber]`, and executes the validation callback `validateAndApplyTransaction`:
   - Card existence (`05`)
   - Card status `ACTIVE` (`10` if `BLOCKED`)
   - PIN verification via `utils.VerifyPIN` (`06`)
   - Transaction type `withdraw` or `topup` (`11`)
   - Positive `int64` amount (`12`)
   - Withdrawal balance check (`99`) or top-up `int64` overflow check (`13`)
3. Regardless of whether validation succeeds or fails (including nonexistent cards), the generated `models.Transaction` record is appended to `s.transactions[cardNumber]` inside the same `s.mu.Lock()` critical section. The card balance is updated only if validation succeeded.
4. Because balance validation, balance mutation, and transaction logging occur under the same exclusive lock, concurrent withdrawals on the same card are strictly serialized and can never spend the same balance twice or diverge from logged history.

## Security & Identifiers

- **PIN Hashing & Verification ([utils/security.go](../utils/security.go)):** `HashPIN` computes `sha256.Sum256` and returns lowercase hex. `VerifyPIN` hashes the incoming PIN and compares against `storedHash` using `crypto/subtle.ConstantTimeCompare` to avoid timing side channels. Plaintext PINs and `PINHash` are never written to transaction logs or API responses.
  - *Production Consideration:* Fast, unsalted SHA-256 hashing meets this assessment's specification, but it is not recommended in production for low-entropy numeric PINs (which have a small keyspace and are vulnerable to offline brute-force/rainbow-table attacks if hashes leak). Production systems should use a salted, memory-hard/slow KDF (such as Argon2id or bcrypt) or delegate PIN verification to an HSM.
- **Transaction IDs ([utils/transaction.go](../utils/transaction.go)):** `GenerateTransactionID` reads 8 random bytes from `crypto/rand` and formats them as `TXN-<16-hex-chars>`, avoiding timestamp-only collisions.
- **IST Timestamps ([utils/transaction.go](../utils/transaction.go)):** Embeds Go's standard `time/tzdata` package and loads `Asia/Kolkata` via `time.LoadLocation("Asia/Kolkata")` and `time.Now().In(loc)`. Timestamps serialize in RFC3339 format with the `+05:30` offset.

---

See also: [README.md](../README.md) · [API_DOCUMENTATION.md](./API_DOCUMENTATION.md) · [TESTING.md](./TESTING.md)
