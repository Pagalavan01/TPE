package storage

import (
	"errors"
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
)

// MemoryStore provides thread-safe in-memory storage for payment cards.
// All values are stored and returned by value so callers cannot mutate internal map state.
type MemoryStore struct {
	mu    sync.RWMutex
	cards map[string]models.Card
}

// NewMemoryStore initializes an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		cards: make(map[string]models.Card),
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
