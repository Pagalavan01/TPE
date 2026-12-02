package services

import (
	"errors"
	"math"
	"strings"

	"transaction-processing-engine/models"
	"transaction-processing-engine/storage"
	"transaction-processing-engine/utils"
)

// Assessment-mandated response codes.
const (
	RespCodeSuccess             = "00"
	RespCodeInvalidCard         = "05"
	RespCodeInvalidPIN          = "06"
	RespCodeInsufficientBalance = "99"
)

// Application-level response codes (defined by the application for validations not
// explicitly assigned a code by the assessment).
const (
	RespCodeCardBlocked            = "10"
	RespCodeInvalidTransactionType = "11"
	RespCodeInvalidAmount          = "12"
	RespCodeBalanceOverflow        = "13"
	RespCodeMalformedRequest       = "14"
	RespCodeMissingFields          = "15"
	RespCodeMethodNotAllowed       = "16"
	RespCodeInternalError          = "96"
)

var (
	errMissingFields          = errors.New("missing required fields")
	errCardBlocked            = errors.New("card is blocked")
	errInvalidPIN             = errors.New("invalid PIN")
	errInvalidTransactionType = errors.New("invalid transaction type")
	errInvalidAmount          = errors.New("amount must be greater than zero")
	errInsufficientBalance    = errors.New("insufficient balance")
	errBalanceOverflow        = errors.New("balance overflow")
)

// CardStore defines the storage contract required by TransactionService.
type CardStore interface {
	GetCard(cardNumber string) (models.Card, error)
	UpdateCardAtomic(cardNumber string, fn func(card models.Card) (models.Card, error)) (models.Card, error)
	UpdateCardWithTransaction(
		cardNumber string,
		fn func(card models.Card, exists bool) (updatedCard models.Card, tx models.Transaction, applyCardUpdate bool, err error),
	) (models.Card, models.Transaction, error)
	GetTransactionsByCard(cardNumber string) ([]models.Transaction, error)
}

// TransactionRequest represents an authorization request to withdraw or top up funds.
type TransactionRequest struct {
	CardNumber string `json:"cardNumber"`
	PIN        string `json:"pin"`
	Type       string `json:"type"`
	Amount     int64  `json:"amount"`
}

// TransactionResponse represents the standardized authorization response.
type TransactionResponse struct {
	Status   string `json:"status"`
	RespCode string `json:"respCode"`
	Balance  *int64 `json:"balance,omitempty"`
	Message  string `json:"message,omitempty"`
}

// TransactionService orchestrates card validation and atomic balance updates.
type TransactionService struct {
	store CardStore
}

// NewTransactionService creates a TransactionService backed by store.
func NewTransactionService(store CardStore) *TransactionService {
	return &TransactionService{store: store}
}

// ProcessTransaction validates, executes, and atomically logs a withdrawal or top-up.
func (s *TransactionService) ProcessTransaction(req TransactionRequest) TransactionResponse {
	if s == nil || s.store == nil {
		return failedResponse(RespCodeInternalError, "Internal server error")
	}

	if strings.TrimSpace(req.CardNumber) == "" {
		return failedResponse(RespCodeMissingFields, "Missing required fields")
	}

	txnID, err := utils.GenerateTransactionID()
	if err != nil {
		return failedResponse(RespCodeInternalError, "Internal server error")
	}

	timestamp, err := utils.NowIST()
	if err != nil {
		return failedResponse(RespCodeInternalError, "Internal server error")
	}

	updated, _, err := s.store.UpdateCardWithTransaction(
		req.CardNumber,
		func(card models.Card, exists bool) (models.Card, models.Transaction, bool, error) {
			tx := models.Transaction{
				TransactionID: txnID,
				CardNumber:    req.CardNumber,
				Type:          req.Type,
				Amount:        req.Amount,
				Status:        models.TransactionStatusFailed,
				Timestamp:     timestamp,
			}

			updatedCard, txErr := validateAndApplyTransaction(card, exists, req)
			if txErr != nil {
				tx.FailureReason = mapErrorToResponse(txErr).Message
				return models.Card{}, tx, false, txErr
			}

			tx.Status = models.TransactionStatusSuccess
			return updatedCard, tx, true, nil
		},
	)

	if err != nil {
		return mapErrorToResponse(err)
	}

	balance := updated.Balance
	return TransactionResponse{
		Status:   models.TransactionStatusSuccess,
		RespCode: RespCodeSuccess,
		Balance:  &balance,
	}
}

func validateAndApplyTransaction(card models.Card, exists bool, req TransactionRequest) (models.Card, error) {
	if req.PIN == "" || strings.TrimSpace(req.Type) == "" {
		return models.Card{}, errMissingFields
	}
	if !exists {
		return models.Card{}, storage.ErrCardNotFound
	}
	if card.Status != models.CardStatusActive {
		return models.Card{}, errCardBlocked
	}
	if !utils.VerifyPIN(req.PIN, card.PINHash) {
		return models.Card{}, errInvalidPIN
	}
	if req.Type != models.TransactionTypeWithdraw && req.Type != models.TransactionTypeTopup {
		return models.Card{}, errInvalidTransactionType
	}
	if req.Amount <= 0 {
		return models.Card{}, errInvalidAmount
	}

	switch req.Type {
	case models.TransactionTypeWithdraw:
		if card.Balance < req.Amount {
			return models.Card{}, errInsufficientBalance
		}
		card.Balance -= req.Amount
		return card, nil

	case models.TransactionTypeTopup:
		if card.Balance > 0 && req.Amount > math.MaxInt64-card.Balance {
			return models.Card{}, errBalanceOverflow
		}
		card.Balance += req.Amount
		return card, nil

	default:
		return models.Card{}, errInvalidTransactionType
	}
}

func mapErrorToResponse(err error) TransactionResponse {
	switch {
	case errors.Is(err, errMissingFields):
		return failedResponse(RespCodeMissingFields, "Missing required fields")
	case errors.Is(err, storage.ErrCardNotFound):
		return failedResponse(RespCodeInvalidCard, "Invalid card")
	case errors.Is(err, errCardBlocked):
		return failedResponse(RespCodeCardBlocked, "Card is blocked")
	case errors.Is(err, errInvalidPIN):
		return failedResponse(RespCodeInvalidPIN, "Invalid PIN")
	case errors.Is(err, errInvalidTransactionType):
		return failedResponse(RespCodeInvalidTransactionType, "Invalid transaction type")
	case errors.Is(err, errInvalidAmount):
		return failedResponse(RespCodeInvalidAmount, "Amount must be greater than zero")
	case errors.Is(err, errInsufficientBalance):
		return failedResponse(RespCodeInsufficientBalance, "Insufficient balance")
	case errors.Is(err, errBalanceOverflow):
		return failedResponse(RespCodeBalanceOverflow, "Balance overflow")
	default:
		return failedResponse(RespCodeInternalError, "Internal server error")
	}
}

func failedResponse(respCode, message string) TransactionResponse {
	return TransactionResponse{
		Status:   models.TransactionStatusFailed,
		RespCode: respCode,
		Message:  message,
	}
}
