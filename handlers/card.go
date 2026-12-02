package handlers

import (
	"net/http"
	"strings"

	"transaction-processing-engine/services"
)

// CardHandler handles HTTP inquiries for card balances and transaction histories.
type CardHandler struct {
	service *services.TransactionService
}

// NewCardHandler creates a CardHandler using service.
func NewCardHandler(service *services.TransactionService) *CardHandler {
	return &CardHandler{service: service}
}

// HandleBalance processes GET /api/card/balance/{cardNumber} requests.
func (h *CardHandler) HandleBalance(w http.ResponseWriter, r *http.Request) {
	cardNumber, ok := extractValidatedCardNumber(w, r)
	if !ok {
		return
	}

	bal, errResp := h.service.GetBalance(cardNumber)
	if errResp != nil {
		writeJSON(w, httpStatusForRespCode(errResp.RespCode), errResp)
		return
	}

	writeJSON(w, http.StatusOK, bal)
}

// HandleTransactionHistory processes GET /api/card/transactions/{cardNumber} requests.
func (h *CardHandler) HandleTransactionHistory(w http.ResponseWriter, r *http.Request) {
	cardNumber, ok := extractValidatedCardNumber(w, r)
	if !ok {
		return
	}

	hist, errResp := h.service.GetTransactionHistory(cardNumber)
	if errResp != nil {
		writeJSON(w, httpStatusForRespCode(errResp.RespCode), errResp)
		return
	}

	writeJSON(w, http.StatusOK, hist)
}

func extractValidatedCardNumber(w http.ResponseWriter, r *http.Request) (string, bool) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, services.RespCodeMethodNotAllowed, "Method not allowed")
		return "", false
	}

	cardNumber := r.PathValue("cardNumber")
	if strings.TrimSpace(cardNumber) == "" {
		writeError(w, http.StatusBadRequest, services.RespCodeMissingFields, "Card number is required")
		return "", false
	}

	if !isValidCardNumberFormat(cardNumber) {
		writeError(w, http.StatusBadRequest, services.RespCodeMalformedRequest, "Malformed card number")
		return "", false
	}

	return cardNumber, true
}

func isValidCardNumberFormat(cardNumber string) bool {
	if len(cardNumber) > 32 {
		return false
	}
	for i := 0; i < len(cardNumber); i++ {
		c := cardNumber[i]
		isDigit := c >= '0' && c <= '9'
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		if !isDigit && !isAlpha {
			return false
		}
	}
	return true
}
