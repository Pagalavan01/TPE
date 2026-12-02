# API Documentation — Transaction Processing Engine

Base URL (default local server): `http://localhost:8080`

All JSON endpoints set `Content-Type: application/json`.

---

## Seeded Test Cards

At startup, `storage.SeedSampleCards` populates the in-memory store with:

| Card Number        | Card Holder | PIN    | Initial Balance | Status    |
| ------------------ | ----------- | ------ | --------------- | --------- |
| `4123456789012345` | John Doe    | `1234` | `1000`          | `ACTIVE`  |
| `4987654321098765` | Jane Smith  | `5678` | `500`           | `BLOCKED` |

*(Plaintext PINs are only used during startup seeding to compute SHA-256 hashes; they are never stored or returned.)*

---

## 1. Health Check

Checks whether the HTTP server is running.

- **Method & URL:** `GET /health`
- **Request Headers:** None required
- **Path/Body Parameters:** None

### Success Response (`200 OK`)

```json
{
  "status": "OK",
  "message": "Transaction Processing Engine is running"
}
```

### Failure Response (`405 Method Not Allowed`)

Returned when any HTTP method other than `GET` is used (includes `Allow: GET` header, plain-text body `Method Not Allowed`).

### cURL Example (PowerShell)

```powershell
curl.exe -i http://localhost:8080/health
```

---

## 2. Process Transaction

Authorizes and processes a `withdraw` or `topup` transaction atomically and logs both successful and failed attempts.

- **Method & URL:** `POST /api/transaction`
- **Request Headers:** `Content-Type: application/json`
- **Request Body:**

| Field        | Type     | Required | Description                              |
| ------------ | -------- | -------- | ---------------------------------------- |
| `cardNumber` | `string` | Yes      | Target card number                       |
| `pin`        | `string` | Yes      | Card PIN (verified against SHA-256 hash) |
| `type`       | `string` | Yes      | `"withdraw"` or `"topup"`                |
| `amount`     | `int64`  | Yes      | Positive integer amount (`> 0`)          |

### Success Response (`200 OK`)

```json
{
  "status": "SUCCESS",
  "respCode": "00",
  "balance": 800
}
```

### Failure Response Examples

**Invalid Card (`404 Not Found`):**
```json
{
  "status": "FAILED",
  "respCode": "05",
  "message": "Invalid card"
}
```

**Invalid PIN (`401 Unauthorized`):**
```json
{
  "status": "FAILED",
  "respCode": "06",
  "message": "Invalid PIN"
}
```

**Insufficient Balance (`422 Unprocessable Entity`):**
```json
{
  "status": "FAILED",
  "respCode": "99",
  "message": "Insufficient balance"
}
```

**Blocked Card (`403 Forbidden`):**
```json
{
  "status": "FAILED",
  "respCode": "10",
  "message": "Card is blocked"
}
```

### Response & HTTP Status Codes

**Assessment-mandated response codes:**

| `respCode` | `status`  | `message`              | HTTP Status                | Meaning                                         |
| ---------- | --------- | ---------------------- | -------------------------- | ----------------------------------------------- |
| `00`       | `SUCCESS` | *(omitted)*            | `200 OK`                   | Transaction authorized; returns updated `balance` |
| `05`       | `FAILED`  | `Invalid card`         | `404 Not Found`            | Card number not found                           |
| `06`       | `FAILED`  | `Invalid PIN`          | `401 Unauthorized`         | Supplied PIN does not match stored hash         |
| `99`       | `FAILED`  | `Insufficient balance` | `422 Unprocessable Entity` | Withdrawal exceeds available balance            |

**Application-level response codes:**

| `respCode` | `status` | `message`                         | HTTP Status                 | Meaning                                                    |
| ---------- | -------- | --------------------------------- | --------------------------- | ---------------------------------------------------------- |
| `10`       | `FAILED` | `Card is blocked`                 | `403 Forbidden`             | Card status is `BLOCKED`                                   |
| `11`       | `FAILED` | `Invalid transaction type`        | `400 Bad Request`           | `type` is not `withdraw` or `topup`                        |
| `12`       | `FAILED` | `Amount must be greater than zero` | `400 Bad Request`          | `amount <= 0`                                              |
| `13`       | `FAILED` | `Balance overflow`                | `422 Unprocessable Entity`  | Top-up would overflow `int64`                              |
| `14`       | `FAILED` | `Invalid JSON request body`       | `400 Bad Request`           | Malformed JSON, trailing tokens, or `int64` decode overflow |
| `15`       | `FAILED` | `Missing required fields`         | `400 Bad Request`           | Empty/missing `cardNumber`, `pin`, `type`, or `amount`     |
| `16`       | `FAILED` | `Method not allowed`              | `405 Method Not Allowed`    | HTTP method other than `POST` (`Allow: POST`)              |
| `96`       | `FAILED` | `Internal server error`           | `500 Internal Server Error` | Unexpected internal error                                  |

### cURL Examples (PowerShell)

**Successful withdrawal (`1000` → `800`):**
```powershell
curl.exe -i -X POST http://localhost:8080/api/transaction `
  -H "Content-Type: application/json" `
  -d '{"cardNumber":"4123456789012345","pin":"1234","type":"withdraw","amount":200}'
```

**Successful top-up (`800` → `1300`):**
```powershell
curl.exe -i -X POST http://localhost:8080/api/transaction `
  -H "Content-Type: application/json" `
  -d '{"cardNumber":"4123456789012345","pin":"1234","type":"topup","amount":500}'
```

**Failed transaction (Invalid PIN):**
```powershell
curl.exe -i -X POST http://localhost:8080/api/transaction `
  -H "Content-Type: application/json" `
  -d '{"cardNumber":"4123456789012345","pin":"9999","type":"withdraw","amount":100}'
```

---

## 3. Card Balance Retrieval

Retrieves the current balance for a card in `INR`.

- **Method & URL:** `GET /api/card/balance/{cardNumber}`
- **Request Headers:** None required
- **Path Parameters:**
  - `cardNumber` (`string`, alphanumeric, max 32 chars)

### Success Response (`200 OK`)

```json
{
  "cardNumber": "4123456789012345",
  "balance": 1300,
  "currency": "INR"
}
```

### Failure Responses

| Condition                                | HTTP Status              | JSON Body                                                                 |
| ---------------------------------------- | ------------------------ | ------------------------------------------------------------------------- |
| Missing card number (`/api/card/balance/`) | `400 Bad Request`      | `{"status":"FAILED","respCode":"15","message":"Card number is required"}` |
| Malformed card number (non-alphanumeric) | `400 Bad Request`        | `{"status":"FAILED","respCode":"14","message":"Malformed card number"}`   |
| Nonexistent card                         | `404 Not Found`          | `{"status":"FAILED","respCode":"05","message":"Invalid card"}`            |
| Unsupported HTTP method                  | `405 Method Not Allowed` | `{"status":"FAILED","respCode":"16","message":"Method not allowed"}`      |

### cURL Example (PowerShell)

```powershell
curl.exe -i http://localhost:8080/api/card/balance/4123456789012345
```

---

## 4. Card Transaction History

Retrieves all logged transactions (both `SUCCESS` and `FAILED`) for a card in reverse chronological order (newest first), with IST (`+05:30`) RFC3339 timestamps.

- **Method & URL:** `GET /api/card/transactions/{cardNumber}`
- **Request Headers:** None required
- **Path Parameters:**
  - `cardNumber` (`string`, alphanumeric, max 32 chars)

### Success Response (`200 OK`)

With transactions (note `failureReason` is omitted on `SUCCESS` entries):

```json
{
  "cardNumber": "4123456789012345",
  "transactions": [
    {
      "transactionId": "TXN-2ea917838d2694f3",
      "type": "withdraw",
      "amount": 100,
      "status": "FAILED",
      "timestamp": "2026-12-02T12:02:15.8327055+05:30",
      "failureReason": "Invalid PIN"
    },
    {
      "transactionId": "TXN-9244a8de3b151934",
      "type": "topup",
      "amount": 500,
      "status": "SUCCESS",
      "timestamp": "2026-12-02T12:02:15.8139169+05:30"
    }
  ]
}
```

When a valid card has no transactions yet:

```json
{
  "cardNumber": "4123456789012345",
  "transactions": []
}
```

### Failure Responses

Same error status codes and JSON structure as Balance Retrieval (`400` missing/malformed, `404` invalid card `05`, `405` method not allowed `16`).

### cURL Example (PowerShell)

```powershell
curl.exe -i http://localhost:8080/api/card/transactions/4123456789012345
```

---

See also: [README.md](../README.md) · [ARCHITECTURE.md](./ARCHITECTURE.md) · [TESTING.md](./TESTING.md)
