package models

import "time"

// Transaction type constants define supported payment operations.
const (
	TransactionTypeWithdraw = "withdraw"
	TransactionTypeTopup    = "topup"
)

// Transaction status constants define the outcome of a transaction.
const (
	TransactionStatusSuccess = "SUCCESS"
	TransactionStatusFailed  = "FAILED"
)

// Transaction represents a card transaction record.
type Transaction struct {
	TransactionID string    `json:"transactionId"`
	CardNumber    string    `json:"cardNumber"`
	Type          string    `json:"type"`
	Amount        int64     `json:"amount"`
	Status        string    `json:"status"`
	Timestamp     time.Time `json:"timestamp"`
	FailureReason string    `json:"failureReason,omitempty"`
}
