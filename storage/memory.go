package storage

import (
	"errors"
	"sort"
	"sync"

	"transaction-processing-engine/models"
)

var (
	// ErrCardNotFound is returned when a requested card does not exist in storage.
	ErrCardNotFound = errors.New("card not found")
	// ErrCardAlreadyExists is returned when attempting to add a card with an existing card number.
	ErrCardAlreadyExists = errors.New("card already exists")
	// ErrInvalidCardNumber is returned when a card has an empty card number.
	ErrInvalidCardNumber = errors.New("card number cannot be empty")
	// ErrInvalidTransactionID is returned when a transaction has an empty transaction ID.
	ErrInvalidTransactionID = errors.New("transaction ID cannot be empty")
)

// MemoryStore provides thread-safe in-memory storage for payment cards and transaction history.
// All values are stored and returned by value so callers cannot mutate internal map or slice state.
type MemoryStore struct {
	mu           sync.RWMutex
	cards        map[string]models.Card
	transactions map[string][]models.Transaction
}

// NewMemoryStore initializes an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		cards:        make(map[string]models.Card),
		transactions: make(map[string][]models.Transaction),
	}
}

// AddCard inserts a new card into the store. It returns ErrInvalidCardNumber if the
// card number is empty, or ErrCardAlreadyExists if the card number is already present.
func (s *MemoryStore) AddCard(card models.Card) error {
	if card.CardNumber == "" {
		return ErrInvalidCardNumber
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.cards[card.CardNumber]; exists {
		return ErrCardAlreadyExists
	}

	s.cards[card.CardNumber] = card
	return nil
}

// GetCard returns a copy of the card matching cardNumber, or ErrCardNotFound if absent.
func (s *MemoryStore) GetCard(cardNumber string) (models.Card, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	card, exists := s.cards[cardNumber]
	if !exists {
		return models.Card{}, ErrCardNotFound
	}

	return card, nil
}

// UpdateCard replaces an existing card's record in the store, or returns ErrCardNotFound
// if no card with the given card number exists.
func (s *MemoryStore) UpdateCard(card models.Card) error {
	if card.CardNumber == "" {
		return ErrInvalidCardNumber
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.cards[card.CardNumber]; !exists {
		return ErrCardNotFound
	}

	s.cards[card.CardNumber] = card
	return nil
}

// UpdateCardAtomic executes fn while holding the store's write lock so validation and
// balance modification occur atomically. If fn returns an error, the stored card is unchanged.
func (s *MemoryStore) UpdateCardAtomic(cardNumber string, fn func(card models.Card) (models.Card, error)) (models.Card, error) {
	if cardNumber == "" {
		return models.Card{}, ErrInvalidCardNumber
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	card, exists := s.cards[cardNumber]
	if !exists {
		return models.Card{}, ErrCardNotFound
	}

	updated, err := fn(card)
	if err != nil {
		return models.Card{}, err
	}

	updated.CardNumber = cardNumber
	s.cards[cardNumber] = updated
	return updated, nil
}

// GetAllCards returns a slice containing copies of all stored cards.
func (s *MemoryStore) GetAllCards() []models.Card {
	s.mu.RLock()
	defer s.mu.RUnlock()

	cards := make([]models.Card, 0, len(s.cards))
	for _, card := range s.cards {
		cards = append(cards, card)
	}

	return cards
}

// UpdateCardWithTransaction atomically executes fn under the store's write lock,
// optionally updates the card record on success, and appends any generated transaction record.
func (s *MemoryStore) UpdateCardWithTransaction(
	cardNumber string,
	fn func(card models.Card, exists bool) (updatedCard models.Card, tx models.Transaction, applyCardUpdate bool, err error),
) (models.Card, models.Transaction, error) {
	if cardNumber == "" {
		return models.Card{}, models.Transaction{}, ErrInvalidCardNumber
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	card, exists := s.cards[cardNumber]
	updatedCard, tx, applyCardUpdate, err := fn(card, exists)

	if tx.TransactionID != "" {
		s.transactions[cardNumber] = append(s.transactions[cardNumber], tx)
	}

	if applyCardUpdate && exists && err == nil {
		updatedCard.CardNumber = cardNumber
		s.cards[cardNumber] = updatedCard
	}

	return updatedCard, tx, err
}

// AddTransaction appends a transaction record for the given card number.
func (s *MemoryStore) AddTransaction(tx models.Transaction) error {
	if tx.TransactionID == "" {
		return ErrInvalidTransactionID
	}
	if tx.CardNumber == "" {
		return ErrInvalidCardNumber
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.transactions[tx.CardNumber] = append(s.transactions[tx.CardNumber], tx)
	return nil
}

// GetTransactionsByCard returns a copy of all transactions for cardNumber in reverse
// chronological order (newest first), or ErrCardNotFound if the card does not exist.
func (s *MemoryStore) GetTransactionsByCard(cardNumber string) ([]models.Transaction, error) {
	if cardNumber == "" {
		return nil, ErrInvalidCardNumber
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, exists := s.cards[cardNumber]; !exists {
		return nil, ErrCardNotFound
	}

	src := s.transactions[cardNumber]
	history := make([]models.Transaction, 0, len(src))
	for i := len(src) - 1; i >= 0; i-- {
		history = append(history, src[i])
	}

	sort.SliceStable(history, func(i, j int) bool {
		return history[i].Timestamp.After(history[j].Timestamp)
	})

	return history, nil
}
