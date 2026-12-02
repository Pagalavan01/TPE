# Testing Guide — Transaction Processing Engine

## Prerequisites

- **Go** `1.27.4` or later (matching the `go 1.27.4` requirement in [go.mod](../go.mod))
- **curl** or **Postman** for manual HTTP testing
- Optional: **CGO / gcc** if running Go's `-race` detector on Windows

---

## Seeded Test Cards

When the server starts (`go run .`), `storage.SeedSampleCards` populates the in-memory store with the following test cards:

| Card Number        | Card Holder|  PIN   | Initial Balance |  Status   |
|--------------------|------------|--------|-----------------|-----------|
| `4123456789012345` | John Doe   | `1234` |     `1000`      | `ACTIVE`  |
| `4987654321098765` | Jane Smith | `5678` |     `500`       | `BLOCKED` |

*(Plaintext PINs are only used during startup seeding to generate SHA-256 hashes; they are never stored or returned by the API.)*

---

## Build, Static Analysis, and Go Test Suite

Run all commands from the repository root (`TPE/`):

1. **Compile all packages:**
   ```bash
   go build ./...
   ```
   Expected: exits with code `0` and no errors.

2. **Run static analysis:**
   ```bash
   go vet ./...
   ```
   Expected: exits with code `0` and no warnings.

3. **Run the full Go unit and `httptest` suite:**
   ```bash
   go test -v ./...
   ```
   Expected: all 5 tested packages pass (`transaction-processing-engine`, `handlers`, `services`, `storage`, `utils`; `models` has no test files).

---

## Postman Setup Instructions

A Postman Collection v2.1 file is included at [TPE.postman_collection.json](./TPE.postman_collection.json).

1. Start the local server:
   ```bash
   go run .
   ```
2. Open Postman → **Import** → select `Docs/TPE.postman_collection.json`.
3. Confirm the collection variable `baseUrl` is set to `http://localhost:8080`.
4. Run requests in order (note that `MemoryStore` resets whenever the server restarts, starting card `4123456789012345` at balance `1000`).

*(Note: Automated Go HTTP tests are verified via `go test ./...`, whereas the Postman collection is provided as an importable artifact and has not been executed inside the Postman GUI during automated verification.)*

---

## Test Cases & Expected Outcomes

### 1. Successful Transactions

| Test Case | Automated Test | Request / Input | Expected Outcome |
|---|---|---|---|
| Health check | `TestHealthHandler` | `GET /health` | `200 OK`, `{"status":"OK","message":"Transaction Processing Engine is running"}` |
| Withdraw funds | `TestProcessTransactionWithdrawSuccess`, `TestHandleTransactionWithdrawSuccess` | Card `4123456789012345`, PIN `1234`, `withdraw`, `200` | `200 OK`, `status: "SUCCESS"`, `respCode: "00"`, `balance: 800`, logged with `TXN-*` ID and IST timestamp |
| Full withdrawal to zero | `TestHandleTransactionFullWithdrawIncludesZeroBalance` | Card `4123456789012345`, PIN `1234`, `withdraw`, `1000` | `200 OK`, `"balance": 0` explicitly present in JSON |
| Top up funds | `TestProcessTransactionTopupSuccess`, `TestHandleTransactionTopupSuccess` | Card `4123456789012345`, PIN `1234`, `topup`, `500` | `200 OK`, `status: "SUCCESS"`, `respCode: "00"`, `balance: 1500` |
| Balance inquiry | `TestCardBalanceEndpoint` | `GET /api/card/balance/4123456789012345` | `200 OK`, `cardNumber`, current `balance`, `currency: "INR"` |
| History inquiry | `TestCardTransactionHistoryEndpoint`, `TestTransactionLoggingSuccessAndFailure` | `GET /api/card/transactions/4123456789012345` | `200 OK`, newest-first list (or `[]` when empty), IST `+05:30` timestamps, no `failureReason` on `SUCCESS` |

### 2. Failed Transaction & Validation Test Cases

Covered in `TestProcessTransactionFailures`, `TestHandleTransactionErrorScenarios`, and `TestCardBalanceEndpoint`:

| Scenario | Input | Expected HTTP Status | Expected `respCode` | Expected `message` |
|---|---|---|---|---|
| Invalid card | `9999999999999999` | `404 Not Found` | `05` | `Invalid card` |
| Incorrect PIN | PIN `0000` / `9999` | `401 Unauthorized` | `06` | `Invalid PIN` |
| Blocked card | Card `4987654321098765`, PIN `5678` | `403 Forbidden` | `10` | `Card is blocked` |
| Insufficient balance | Withdraw `1500` / `2000` from `1000` | `422 Unprocessable Entity` | `99` | `Insufficient balance` |
| Invalid transaction type | `type: "transfer"` / `"refund"` | `400 Bad Request` | `11` | `Invalid transaction type` |
| Zero amount | `amount: 0` | `400 Bad Request` | `12` | `Amount must be greater than zero` |
| Negative amount | `amount: -50` | `400 Bad Request` | `12` | `Amount must be greater than zero` |
| Balance overflow | `topup` of `9223372036854775807` on `1000` | `422 Unprocessable Entity` | `13` | `Balance overflow` |
| Malformed JSON / trailing tokens / `int64` decode overflow | Broken JSON, `{...}{...}`, or `amount: 9223372036854775808` | `400 Bad Request` | `14` | `Invalid JSON request body` |
| Missing required fields | Omitted `cardNumber`, `pin`, `type`, or `amount` | `400 Bad Request` | `15` | `Missing required fields` |
| Unsupported HTTP method | `GET /api/transaction` or `POST /api/card/*` | `405 Method Not Allowed` | `16` | `Method not allowed` |

All failed transaction attempts reaching `ProcessTransaction` are recorded with `status: "FAILED"` and `failureReason`, without altering any card balance.

### 3. Concurrency Test Cases

- **`TestMemoryStoreConcurrentAccess`** (`storage/memory_test.go`): 20 workers perform 50 concurrent read-update cycles plus `GetAllCards` snapshots; verifies final balances match exact expected totals.
- **`TestProcessTransactionConcurrentWithdrawals`** (`services/transaction_test.go`): 20 goroutines simultaneously withdraw `200` from a `1000` balance; verifies exactly `5` succeed, `15` fail with `99`, no negative balances are ever observed, and final balance is `0`.
- **`TestHandleTransactionConcurrentWithdrawals`** (`handlers/transaction_test.go`): 10 concurrent HTTP `POST /api/transaction` withdrawals of `200` on a `1000` balance; verifies `5` succeed, `5` fail with `99`, and final balance is `0`.
- **`TestConcurrentTransactionsAndHistoryConsistency`** (`services/card_test.go`): 15 concurrent withdrawals of `200` on `1000`; verifies final balance `0` and all `15` outcomes (`5` `SUCCESS`, `10` `FAILED`) are logged in transaction history.

### 4. Security Verification

- **PIN Hashing (`TestHashPINConsistency`, `TestHashPINDifferentInputs`, `TestVerifyPIN`):** Verifies SHA-256 outputs are deterministic 64-char hex strings, distinct inputs yield distinct digests, and `VerifyPIN` validates matches via constant-time comparison (`crypto/subtle`).
- **No Sensitive Data Leakage (`TestHandleTransactionErrorScenarios`, `TestCardBalanceEndpoint`, `TestCardTransactionHistoryEndpoint`):** Asserts `pinHash` never appears in transaction error, balance, or history JSON responses, and `Card` / `Transaction` records never store plaintext PINs.
- **Unique IDs & IST Timezone (`TestGenerateTransactionID`, `TestNowIST`):** Verifies `TXN-` IDs generated with `crypto/rand` are unique across runs and timestamps carry the `+05:30` IST offset.

---

See also: [README.md](../README.md) · [ARCHITECTURE.md](./ARCHITECTURE.md) · [API_DOCUMENTATION.md](./API_DOCUMENTATION.md)
