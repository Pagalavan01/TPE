package services

import (
	"errors"
	"time"

	"transaction-processing-engine/storage"
	"transaction-processing-engine/utils"
)

// DefaultCurrency is the currency code returned for card balances.
const DefaultCurrency = "INR"

// BalanceResponse represents the JSON payload for card balance inquiries.
type BalanceResponse struct {
	CardNumber string `json:"cardNumber"`
	Balance    int64  `json:"balance"`
	Currency   string `json:"currency"`
}

// TransactionHistoryItem represents a single transaction entry in card history responses.
type TransactionHistoryItem struct {
	TransactionID string    `json:"transactionId"`
	Type          string    `json:"type"`
	Amount        int64     `json:"amount"`
	Status        string    `json:"status"`
	Timestamp     time.Time `json:"timestamp"`
	FailureReason string    `json:"failureReason,omitempty"`
}

// TransactionHistoryResponse represents the JSON payload for card transaction history inquiries.
type TransactionHistoryResponse struct {
	CardNumber   string                   `json:"cardNumber"`
	Transactions []TransactionHistoryItem `json:"transactions"`
}

// GetBalance retrieves the current balance for cardNumber, or returns a failure response
// if the card does not exist.
func (s *TransactionService) GetBalance(cardNumber string) (BalanceResponse, *TransactionResponse) {
	if s == nil || s.store == nil {
		resp := failedResponse(RespCodeInternalError, "Internal server error")
		return BalanceResponse{}, &resp
	}

	card, err := s.store.GetCard(cardNumber)
	if err != nil {
		resp := mapCardLookupError(err)
		return BalanceResponse{}, &resp
	}

	return BalanceResponse{
		CardNumber: card.CardNumber,
		Balance:    card.Balance,
		Currency:   DefaultCurrency,
	}, nil
}

// GetTransactionHistory retrieves all logged transactions for cardNumber in reverse
// chronological order with timestamps formatted in IST.
func (s *TransactionService) GetTransactionHistory(cardNumber string) (TransactionHistoryResponse, *TransactionResponse) {
	if s == nil || s.store == nil {
		resp := failedResponse(RespCodeInternalError, "Internal server error")
		return TransactionHistoryResponse{}, &resp
	}

	records, err := s.store.GetTransactionsByCard(cardNumber)
	if err != nil {
		resp := mapCardLookupError(err)
		return TransactionHistoryResponse{}, &resp
	}

	istLoc, err := utils.LoadISTLocation()
	if err != nil {
		resp := failedResponse(RespCodeInternalError, "Internal server error")
		return TransactionHistoryResponse{}, &resp
	}

	items := make([]TransactionHistoryItem, 0, len(records))
	for _, rec := range records {
		items = append(items, TransactionHistoryItem{
			TransactionID: rec.TransactionID,
			Type:          rec.Type,
			Amount:        rec.Amount,
			Status:        rec.Status,
			Timestamp:     rec.Timestamp.In(istLoc),
			FailureReason: rec.FailureReason,
		})
	}

	return TransactionHistoryResponse{
		CardNumber:   cardNumber,
		Transactions: items,
	}, nil
}

func mapCardLookupError(err error) TransactionResponse {
	switch {
	case errors.Is(err, storage.ErrCardNotFound):
		return failedResponse(RespCodeInvalidCard, "Invalid card")
	case errors.Is(err, storage.ErrInvalidCardNumber):
		return failedResponse(RespCodeMissingFields, "Card number is required")
	default:
		return failedResponse(RespCodeInternalError, "Internal server error")
	}
}
