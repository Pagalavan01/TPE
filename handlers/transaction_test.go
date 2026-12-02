package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"transaction-processing-engine/models"
	"transaction-processing-engine/services"
	"transaction-processing-engine/storage"
)

func newTestHandler(t *testing.T) (*TransactionHandler, *storage.MemoryStore) {
	t.Helper()
	store := storage.NewMemoryStore()
	if err := storage.SeedSampleCards(store); err != nil {
		t.Fatalf("failed to seed sample cards: %v", err)
	}
	svc := services.NewTransactionService(store)
	return NewTransactionHandler(svc), store
}

func doTransactionRequest(t *testing.T, h *TransactionHandler, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/transaction", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.HandleTransaction(rec, req)
	return rec
}

func TestHandleTransactionWithdrawSuccess(t *testing.T) {
	h, _ := newTestHandler(t)
	rec := doTransactionRequest(t, h, http.MethodPost, `{
		"cardNumber": "4123456789012345",
		"pin": "1234",
		"type": "withdraw",
		"amount": 200
	}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body=%s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}

	var resp services.TransactionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resp.Status != models.TransactionStatusSuccess || resp.RespCode != services.RespCodeSuccess {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if resp.Balance == nil || *resp.Balance != 800 {
		t.Fatalf("balance = %v, want 800", resp.Balance)
	}
}

func TestHandleTransactionFullWithdrawIncludesZeroBalance(t *testing.T) {
	h, _ := newTestHandler(t)
	rec := doTransactionRequest(t, h, http.MethodPost, `{
		"cardNumber": "4123456789012345",
		"pin": "1234",
		"type": "withdraw",
		"amount": 1000
	}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	val, exists := raw["balance"]
	if !exists || val != float64(0) {
		t.Fatalf("expected explicit balance=0 in JSON, got %v", rec.Body.String())
	}
}

func TestHandleTransactionTopupSuccess(t *testing.T) {
	h, _ := newTestHandler(t)
	rec := doTransactionRequest(t, h, http.MethodPost, `{
		"cardNumber": "4123456789012345",
		"pin": "1234",
		"type": "topup",
		"amount": 500
	}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var resp services.TransactionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resp.Status != models.TransactionStatusSuccess || resp.RespCode != services.RespCodeSuccess {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if resp.Balance == nil || *resp.Balance != 1500 {
		t.Fatalf("balance = %v, want 1500", resp.Balance)
	}
}

func TestHandleTransactionErrorScenarios(t *testing.T) {
	tests := []struct {
		name         string
		method       string
		body         string
		wantStatus   int
		wantRespCode string
	}{
		{
			name:         "unsupported HTTP method",
			method:       http.MethodGet,
			body:         "",
			wantStatus:   http.StatusMethodNotAllowed,
			wantRespCode: services.RespCodeMethodNotAllowed,
		},
		{
			name:         "malformed JSON",
			method:       http.MethodPost,
			body:         `{"cardNumber": "4123456789012345",`,
			wantStatus:   http.StatusBadRequest,
			wantRespCode: services.RespCodeMalformedRequest,
		},
		{
			name:         "trailing JSON tokens",
			method:       http.MethodPost,
			body:         `{"cardNumber":"4123456789012345","pin":"1234","type":"withdraw","amount":10}{"extra":true}`,
			wantStatus:   http.StatusBadRequest,
			wantRespCode: services.RespCodeMalformedRequest,
		},
		{
			name:         "amount overflow during JSON decode",
			method:       http.MethodPost,
			body:         `{"cardNumber":"4123456789012345","pin":"1234","type":"topup","amount":9223372036854775808}`,
			wantStatus:   http.StatusBadRequest,
			wantRespCode: services.RespCodeMalformedRequest,
		},
		{
			name:         "missing cardNumber",
			method:       http.MethodPost,
			body:         `{"pin":"1234","type":"withdraw","amount":100}`,
			wantStatus:   http.StatusBadRequest,
			wantRespCode: services.RespCodeMissingFields,
		},
		{
			name:         "missing pin",
			method:       http.MethodPost,
			body:         `{"cardNumber":"4123456789012345","type":"withdraw","amount":100}`,
			wantStatus:   http.StatusBadRequest,
			wantRespCode: services.RespCodeMissingFields,
		},
		{
			name:         "missing type",
			method:       http.MethodPost,
			body:         `{"cardNumber":"4123456789012345","pin":"1234","amount":100}`,
			wantStatus:   http.StatusBadRequest,
			wantRespCode: services.RespCodeMissingFields,
		},
		{
			name:         "missing amount",
			method:       http.MethodPost,
			body:         `{"cardNumber":"4123456789012345","pin":"1234","type":"withdraw"}`,
			wantStatus:   http.StatusBadRequest,
			wantRespCode: services.RespCodeMissingFields,
		},
		{
			name:         "invalid card",
			method:       http.MethodPost,
			body:         `{"cardNumber":"9999999999999999","pin":"1234","type":"withdraw","amount":100}`,
			wantStatus:   http.StatusNotFound,
			wantRespCode: services.RespCodeInvalidCard,
		},
		{
			name:         "invalid PIN",
			method:       http.MethodPost,
			body:         `{"cardNumber":"4123456789012345","pin":"9999","type":"withdraw","amount":100}`,
			wantStatus:   http.StatusUnauthorized,
			wantRespCode: services.RespCodeInvalidPIN,
		},
		{
			name:         "blocked card",
			method:       http.MethodPost,
			body:         `{"cardNumber":"4987654321098765","pin":"5678","type":"withdraw","amount":100}`,
			wantStatus:   http.StatusForbidden,
			wantRespCode: services.RespCodeCardBlocked,
		},
		{
			name:         "insufficient balance",
			method:       http.MethodPost,
			body:         `{"cardNumber":"4123456789012345","pin":"1234","type":"withdraw","amount":2000}`,
			wantStatus:   http.StatusUnprocessableEntity,
			wantRespCode: services.RespCodeInsufficientBalance,
		},
		{
			name:         "invalid transaction type",
			method:       http.MethodPost,
			body:         `{"cardNumber":"4123456789012345","pin":"1234","type":"refund","amount":100}`,
			wantStatus:   http.StatusBadRequest,
			wantRespCode: services.RespCodeInvalidTransactionType,
		},
		{
			name:         "zero amount",
			method:       http.MethodPost,
			body:         `{"cardNumber":"4123456789012345","pin":"1234","type":"withdraw","amount":0}`,
			wantStatus:   http.StatusBadRequest,
			wantRespCode: services.RespCodeInvalidAmount,
		},
		{
			name:         "negative amount",
			method:       http.MethodPost,
			body:         `{"cardNumber":"4123456789012345","pin":"1234","type":"withdraw","amount":-50}`,
			wantStatus:   http.StatusBadRequest,
			wantRespCode: services.RespCodeInvalidAmount,
		},
		{
			name:         "balance overflow",
			method:       http.MethodPost,
			body:         `{"cardNumber":"4123456789012345","pin":"1234","type":"topup","amount":9223372036854775807}`,
			wantStatus:   http.StatusUnprocessableEntity,
			wantRespCode: services.RespCodeBalanceOverflow,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := newTestHandler(t)
			rec := doTransactionRequest(t, h, tc.method, tc.body)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body=%s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", ct)
			}
			if bytes.Contains(rec.Body.Bytes(), []byte("pinHash")) {
				t.Fatal("response leaked pinHash")
			}

			var resp services.TransactionResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("failed to decode JSON response: %v", err)
			}
			if resp.Status != models.TransactionStatusFailed {
				t.Fatalf("status = %q, want %q", resp.Status, models.TransactionStatusFailed)
			}
			if resp.RespCode != tc.wantRespCode {
				t.Fatalf("respCode = %q, want %q", resp.RespCode, tc.wantRespCode)
			}
		})
	}
}

func TestHandleTransactionConcurrentWithdrawals(t *testing.T) {
	h, store := newTestHandler(t)
	const workers = 10
	payload := `{"cardNumber":"4123456789012345","pin":"1234","type":"withdraw","amount":200}`

	var okCount atomic.Int64
	var failCount atomic.Int64
	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := doTransactionRequest(t, h, http.MethodPost, payload)
			var resp services.TransactionResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Errorf("failed to decode response: %v", err)
				return
			}
			switch resp.RespCode {
			case services.RespCodeSuccess:
				okCount.Add(1)
			case services.RespCodeInsufficientBalance:
				failCount.Add(1)
			default:
				t.Errorf("unexpected respCode: %q", resp.RespCode)
			}
		}()
	}

	wg.Wait()

	if okCount.Load() != 5 || failCount.Load() != 5 {
		t.Fatalf("ok=%d fail=%d, want ok=5 fail=5", okCount.Load(), failCount.Load())
	}

	card, err := store.GetCard("4123456789012345")
	if err != nil {
		t.Fatalf("GetCard failed: %v", err)
	}
	if card.Balance != 0 {
		t.Fatalf("final balance = %d, want 0", card.Balance)
	}
}
