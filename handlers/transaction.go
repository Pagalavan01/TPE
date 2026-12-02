package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"transaction-processing-engine/models"
	"transaction-processing-engine/services"
)

const maxRequestBodyBytes = 1 << 20 // 1 MiB

type transactionHTTPRequest struct {
	CardNumber string `json:"cardNumber"`
	PIN        string `json:"pin"`
	Type       string `json:"type"`
	Amount     *int64 `json:"amount"`
}

// TransactionHandler handles HTTP requests for card transactions.
type TransactionHandler struct {
	service *services.TransactionService
}

// NewTransactionHandler creates a TransactionHandler using service.
func NewTransactionHandler(service *services.TransactionService) *TransactionHandler {
	return &TransactionHandler{service: service}
}

// HandleTransaction processes POST /api/transaction requests.
func (h *TransactionHandler) HandleTransaction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, services.RespCodeMethodNotAllowed, "Method not allowed")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	dec := json.NewDecoder(r.Body)

	var req transactionHTTPRequest
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, services.RespCodeMalformedRequest, "Invalid JSON request body")
		return
	}

	// Reject payloads containing extra trailing JSON tokens.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, services.RespCodeMalformedRequest, "Invalid JSON request body")
		return
	}

	if strings.TrimSpace(req.CardNumber) == "" ||
		req.PIN == "" ||
		strings.TrimSpace(req.Type) == "" ||
		req.Amount == nil {
		writeError(w, http.StatusBadRequest, services.RespCodeMissingFields, "Missing required fields")
		return
	}

	resp := h.service.ProcessTransaction(services.TransactionRequest{
		CardNumber: req.CardNumber,
		PIN:        req.PIN,
		Type:       req.Type,
		Amount:     *req.Amount,
	})

	writeJSON(w, httpStatusForRespCode(resp.RespCode), resp)
}

func writeError(w http.ResponseWriter, statusCode int, respCode, message string) {
	writeJSON(w, statusCode, services.TransactionResponse{
		Status:   models.TransactionStatusFailed,
		RespCode: respCode,
		Message:  message,
	})
}

func httpStatusForRespCode(respCode string) int {
	switch respCode {
	case services.RespCodeSuccess:
		return http.StatusOK
	case services.RespCodeInvalidCard:
		return http.StatusNotFound
	case services.RespCodeInvalidPIN:
		return http.StatusUnauthorized
	case services.RespCodeCardBlocked:
		return http.StatusForbidden
	case services.RespCodeInvalidTransactionType,
		services.RespCodeInvalidAmount,
		services.RespCodeMalformedRequest,
		services.RespCodeMissingFields:
		return http.StatusBadRequest
	case services.RespCodeInsufficientBalance,
		services.RespCodeBalanceOverflow:
		return http.StatusUnprocessableEntity
	default:
		return http.StatusInternalServerError
	}
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"status":"FAILED","respCode":"96","message":"Internal server error"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	if _, err := w.Write(body); err != nil {
		log.Printf("failed to write JSON response: %v", err)
	}
}
