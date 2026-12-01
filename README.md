# Transaction Processing Engine

A Go backend service that simulates a simplified payment switch authorization engine.

> **Current Scope:**
> - **Phase 1:** Go module initialization, HTTP server, and `GET /health` endpoint.
> - **Phase 2:** Card and transaction data models, thread-safe in-memory card storage with sample seeding, and SHA-256 PIN hashing utilities.

## Prerequisites

- [Go](https://go.dev/dl/) (built and tested with Go `1.27.4`)
- `curl` (or any HTTP client) for testing endpoints

## Verify Go Installation

Confirm Go is installed and available on your `PATH`:

```bash
go version
```

Expected output (version may vary):

```text
go version go1.27.4 windows/amd64
```

## Project Structure

```text
transaction-processing-engine/
├── main.go
├── main_test.go
├── go.mod
├── README.md
├── Structure.md
├── models/
│   ├── card.go
│   └── transaction.go
├── storage/
│   ├── memory.go
│   ├── memory_test.go
│   └── seed.go
└── utils/
    ├── security.go
    └── security_test.go
```

## Running the Application

1. Build the project:

   ```bash
   go build ./...
   ```

2. Run static analysis:

   ```bash
   go vet ./...
   ```

3. Run unit tests:

   ```bash
   go test -v ./...
   ```

4. Start the HTTP server:

   ```bash
   go run .
   ```

The server listens on port `8080`.

## API Endpoints

### Health Check

- **Endpoint:** `GET /health`
- **Success Response:** `200 OK` (`Content-Type: application/json`)

```json
{
  "status": "OK",
  "message": "Transaction Processing Engine is running"
}
```

- **Invalid Method Response:** `405 Method Not Allowed` (with `Allow: GET`)

#### Example Request

```bash
curl -i http://localhost:8080/health
```
