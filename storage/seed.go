package storage

import (
	"errors"

	"transaction-processing-engine/models"
	"transaction-processing-engine/utils"
)

// SampleCards returns the initial development and testing card fixtures
// with SHA-256 hashed PINs.
func SampleCards() []models.Card {
	return []models.Card{
		{
			CardNumber: "4123456789012345",
			CardHolder: "John Doe",
			PINHash:    utils.HashPIN("1234"),
			Balance:    1000,
			Status:     models.CardStatusActive,
		},
		{
			CardNumber: "4987654321098765",
			CardHolder: "Jane Smith",
			PINHash:    utils.HashPIN("5678"),
			Balance:    500,
			Status:     models.CardStatusBlocked,
		},
	}
}

// SeedSampleCards populates store with the default sample cards.
func SeedSampleCards(store *MemoryStore) error {
	if store == nil {
		return errors.New("store cannot be nil")
	}

	for _, card := range SampleCards() {
		if err := store.AddCard(card); err != nil {
			return err
		}
	}
	return nil
}
