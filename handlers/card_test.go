package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"transaction-processing-engine/models"
	"transaction-processing-engine/services"
	"transaction-processing-engine/storage"
)

func newTestRouter(t *testing.T) http.Handler {
	t.Helper()
	store := storage.NewMemoryStore()
	if err := storage.SeedSampleCards(store); err != nil {
		t.Fatalf("failed to seed sample cards: %v", err)
	}
	svc := services.NewTransactionService(store)
	txHandler := NewTransactionHandler(svc)
	cardHandler := NewCardHandler(svc)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/transaction", txHandler.HandleTransaction)
	mux.HandleFunc("/api/card/balance/{cardNumber}", cardHandler.HandleBalance)
	mux.HandleFunc("/api/card/balance/", cardHandler.HandleBalance)
	mux.HandleFunc("/api/card/transactions/{cardNumber}", cardHandler.HandleTransactionHistory)
	mux.HandleFunc("/api/card/transactions/", cardHandler.HandleTransactionHistory)
	return mux
}

func TestCardBalanceEndpoint(t *testing.T) {
	router := newTestRouter(t)

	// Initial balance check
	req := httptest.NewRequest(http.MethodGet, "/api/card/balance/4123456789012345", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	if bytes.Contains(rec.Body.Bytes(), []byte("pinHash")) {
		t.Fatal("balance response exposed pinHash")
	}

	var bal services.BalanceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &bal); err != nil {
		t.Fatalf("failed to decode balance response: %v", err)
	}
	if bal.CardNumber != "4123456789012345" || bal.Balance != 1000 || bal.Currency != "INR" {
		t.Fatalf("unexpected balance response: %+v", bal)
	}

	// Nonexistent card
	req = httptest.NewRequest(http.MethodGet, "/api/card/balance/9999999999999999", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for nonexistent card, got %d", rec.Code)
	}

	// Missing card number
	req = httptest.NewRequest(http.MethodGet, "/api/card/balance/", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing card number, got %d", rec.Code)
	}

	// Malformed card number
	req = httptest.NewRequest(http.MethodGet, "/api/card/balance/bad-card!", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for malformed card number, got %d", rec.Code)
	}

	// Unsupported HTTP method
	req = httptest.NewRequest(http.MethodPost, "/api/card/balance/4123456789012345", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for POST on balance endpoint, got %d", rec.Code)
	}
}

func TestCardTransactionHistoryEndpoint(t *testing.T) {
	router := newTestRouter(t)

	// Empty history returns [] rather than null
	req := httptest.NewRequest(http.MethodGet, "/api/card/transactions/4123456789012345", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"transactions":null`) {
		t.Fatalf("expected empty array [], got null in %s", rec.Body.String())
	}

	// Execute a successful top-up and a failed withdrawal
	txReq := httptest.NewRequest(http.MethodPost, "/api/transaction", strings.NewReader(`{"cardNumber":"4123456789012345","pin":"1234","type":"topup","amount":500}`))
	txRec := httptest.NewRecorder()
	router.ServeHTTP(txRec, txReq)
	if txRec.Code != http.StatusOK {
		t.Fatalf("topup failed: status=%d body=%s", txRec.Code, txRec.Body.String())
	}

	failReq := httptest.NewRequest(http.MethodPost, "/api/transaction", strings.NewReader(`{"cardNumber":"4123456789012345","pin":"0000","type":"withdraw","amount":100}`))
	failRec := httptest.NewRecorder()
	router.ServeHTTP(failRec, failReq)
	if failRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for invalid PIN, got %d", failRec.Code)
	}

	// Fetch updated history
	req = httptest.NewRequest(http.MethodGet, "/api/card/transactions/4123456789012345", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if bytes.Contains(rec.Body.Bytes(), []byte("pinHash")) {
		t.Fatal("history response leaked pinHash")
	}

	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("failed to decode JSON: %v", err)
	}
	txs, ok := payload["transactions"].([]any)
	if !ok || len(txs) != 2 {
		t.Fatalf("expected 2 transactions, got %v", payload["transactions"])
	}

	newest := txs[0].(map[string]any)
	oldest := txs[1].(map[string]any)

	if newest["status"] != models.TransactionStatusFailed || newest["failureReason"] != "Invalid PIN" {
		t.Fatalf("expected newest entry to be failed Invalid PIN, got %+v", newest)
	}
	if oldest["status"] != models.TransactionStatusSuccess {
		t.Fatalf("expected oldest entry to be SUCCESS, got %+v", oldest)
	}
	if _, hasReason := oldest["failureReason"]; hasReason {
		t.Fatalf("successful transaction must not include failureReason: %+v", oldest)
	}
	tsStr, _ := oldest["timestamp"].(string)
	if !strings.HasSuffix(tsStr, "+05:30") {
		t.Fatalf("expected IST timestamp ending in +05:30, got %q", tsStr)
	}

	// Nonexistent card
	req = httptest.NewRequest(http.MethodGet, "/api/card/transactions/9999999999999999", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for nonexistent card, got %d", rec.Code)
	}

	// Unsupported method
	req = httptest.NewRequest(http.MethodPost, "/api/card/transactions/4123456789012345", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for POST on history endpoint, got %d", rec.Code)
	}
}
