package models

// Card status constants represent the allowed lifecycle states of a card.
const (
	CardStatusActive  = "ACTIVE"
	CardStatusBlocked = "BLOCKED"
)

// Card represents a payment card stored in the engine.
// Plaintext PINs are never stored on this model; only the SHA-256 PINHash is kept.
type Card struct {
	CardNumber string `json:"cardNumber"`
	CardHolder string `json:"cardHolder"`
	PINHash    string `json:"pinHash"`
	Balance    int64  `json:"balance"`
	Status     string `json:"status"`
}
