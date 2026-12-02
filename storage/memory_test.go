package storage

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"transaction-processing-engine/models"
	"transaction-processing-engine/utils"
)

func TestMemoryStoreAddAndGetCard(t *testing.T) {
	store := NewMemoryStore()
	card := models.Card{
		CardNumber: "4123456789012345",
		CardHolder: "John Doe",
		PINHash:    utils.HashPIN("1234"),
		Balance:    1000,
		Status:     models.CardStatusActive,
	}

	if err := store.AddCard(card); err != nil {
		t.Fatalf("AddCard failed: %v", err)
	}

	got, err := store.GetCard(card.CardNumber)
	if err != nil {
		t.Fatalf("GetCard failed: %v", err)
	}
	if got != card {
		t.Fatalf("got %+v, want %+v", got, card)
	}

	// Duplicate add should fail cleanly.
	if err := store.AddCard(card); !errors.Is(err, ErrCardAlreadyExists) {
		t.Fatalf("expected ErrCardAlreadyExists, got %v", err)
	}

	// Empty card number should fail cleanly.
	if err := store.AddCard(models.Card{}); !errors.Is(err, ErrInvalidCardNumber) {
		t.Fatalf("expected ErrInvalidCardNumber, got %v", err)
	}
}

func TestMemoryStoreGetNonExistentCard(t *testing.T) {
	store := NewMemoryStore()

	_, err := store.GetCard("0000000000000000")
	if !errors.Is(err, ErrCardNotFound) {
		t.Fatalf("expected ErrCardNotFound, got %v", err)
	}
}

func TestMemoryStoreUpdateCard(t *testing.T) {
	store := NewMemoryStore()
	card := models.Card{
		CardNumber: "4123456789012345",
		CardHolder: "John Doe",
		PINHash:    utils.HashPIN("1234"),
		Balance:    1000,
		Status:     models.CardStatusActive,
	}

	if err := store.UpdateCard(card); !errors.Is(err, ErrCardNotFound) {
		t.Fatalf("expected ErrCardNotFound when updating missing card, got %v", err)
	}

	if err := store.AddCard(card); err != nil {
		t.Fatalf("AddCard failed: %v", err)
	}

	updated := card
	updated.Balance = 1500
	updated.Status = models.CardStatusBlocked

	if err := store.UpdateCard(updated); err != nil {
		t.Fatalf("UpdateCard failed: %v", err)
	}

	got, err := store.GetCard(card.CardNumber)
	if err != nil {
		t.Fatalf("GetCard failed: %v", err)
	}
	if got != updated {
		t.Fatalf("got %+v, want %+v", got, updated)
	}
}

func TestMemoryStoreGetAllCardsAndImmutability(t *testing.T) {
	store := NewMemoryStore()
	if err := SeedSampleCards(store); err != nil {
		t.Fatalf("SeedSampleCards failed: %v", err)
	}

	all := store.GetAllCards()
	if len(all) != 2 {
		t.Fatalf("expected 2 sample cards, got %d", len(all))
	}

	// Mutating the returned slice must not affect the underlying store.
	all[0].Balance = 999999
	stored, err := store.GetCard(all[0].CardNumber)
	if err != nil {
		t.Fatalf("GetCard failed: %v", err)
	}
	if stored.Balance == 999999 {
		t.Fatal("mutating GetAllCards slice modified internal store state")
	}
}

func TestSeedSampleCards(t *testing.T) {
	store := NewMemoryStore()
	if err := SeedSampleCards(store); err != nil {
		t.Fatalf("SeedSampleCards failed: %v", err)
	}

	card1, err := store.GetCard("4123456789012345")
	if err != nil {
		t.Fatalf("expected sample card 1 to exist: %v", err)
	}
	if card1.CardHolder != "John Doe" || card1.Balance != 1000 || card1.Status != models.CardStatusActive {
		t.Fatalf("unexpected sample card 1 attributes: %+v", card1)
	}
	if card1.PINHash == "1234" || !utils.VerifyPIN("1234", card1.PINHash) {
		t.Fatal("expected sample card 1 PINHash to match SHA-256 of 1234")
	}

	card2, err := store.GetCard("4987654321098765")
	if err != nil {
		t.Fatalf("expected sample card 2 to exist: %v", err)
	}
	if card2.Balance != 500 || card2.Status != models.CardStatusBlocked {
		t.Fatalf("unexpected sample card 2 attributes: %+v", card2)
	}
	if card2.PINHash == "5678" || !utils.VerifyPIN("5678", card2.PINHash) {
		t.Fatal("expected sample card 2 PINHash to match SHA-256 of 5678")
	}
}

func TestMemoryStoreConcurrentAccess(t *testing.T) {
	store := NewMemoryStore()
	const workers = 20
	const iterations = 50

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		cardNum := fmt.Sprintf("400000000000%04d", i)
		if err := store.AddCard(models.Card{
			CardNumber: cardNum,
			CardHolder: fmt.Sprintf("User %d", i),
			PINHash:    utils.HashPIN("1234"),
			Balance:    1000,
			Status:     models.CardStatusActive,
		}); err != nil {
			t.Fatalf("initial AddCard failed: %v", err)
		}
	}

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			cardNum := fmt.Sprintf("400000000000%04d", id)
			for j := 0; j < iterations; j++ {
				card, err := store.GetCard(cardNum)
				if err != nil {
					t.Errorf("GetCard failed: %v", err)
					return
				}
				card.Balance += 10
				if err := store.UpdateCard(card); err != nil {
					t.Errorf("UpdateCard failed: %v", err)
					return
				}
				_ = store.GetAllCards()
			}
		}(i)
	}

	wg.Wait()

	for i := 0; i < workers; i++ {
		cardNum := fmt.Sprintf("400000000000%04d", i)
		card, err := store.GetCard(cardNum)
		if err != nil {
			t.Fatalf("final GetCard failed: %v", err)
		}
		wantBalance := int64(1000 + iterations*10)
		if card.Balance != wantBalance {
			t.Fatalf("card %s balance = %d, want %d", cardNum, card.Balance, wantBalance)
		}
	}
}

func TestMemoryStoreUpdateCardAtomicRollback(t *testing.T) {
	store := NewMemoryStore()
	if err := SeedSampleCards(store); err != nil {
		t.Fatalf("SeedSampleCards failed: %v", err)
	}

	sentinel := errors.New("abort update")
	_, err := store.UpdateCardAtomic("4123456789012345", func(card models.Card) (models.Card, error) {
		card.Balance = 0
		return card, sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error, got %v", err)
	}

	card, err := store.GetCard("4123456789012345")
	if err != nil {
		t.Fatalf("GetCard failed: %v", err)
	}
	if card.Balance != 1000 {
		t.Fatalf("balance = %d, want 1000 after aborted atomic update", card.Balance)
	}
}

func TestMemoryStoreTransactionsHistoryAndImmutability(t *testing.T) {
	store := NewMemoryStore()
	if err := SeedSampleCards(store); err != nil {
		t.Fatalf("SeedSampleCards failed: %v", err)
	}

	// Valid card with no transactions returns empty slice, not error.
	empty, err := store.GetTransactionsByCard("4123456789012345")
	if err != nil {
		t.Fatalf("GetTransactionsByCard failed: %v", err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v", empty)
	}

	// Nonexistent card returns ErrCardNotFound.
	if _, err := store.GetTransactionsByCard("9999999999999999"); !errors.Is(err, ErrCardNotFound) {
		t.Fatalf("expected ErrCardNotFound, got %v", err)
	}

	loc, err := utils.LoadISTLocation()
	if err != nil {
		t.Fatalf("LoadISTLocation failed: %v", err)
	}
	t1 := time.Date(2026, 12, 2, 11, 0, 0, 0, loc)
	t2 := t1.Add(time.Minute)

	tx1 := models.Transaction{
		TransactionID: "TXN-1111",
		CardNumber:    "4123456789012345",
		Type:          models.TransactionTypeWithdraw,
		Amount:        100,
		Status:        models.TransactionStatusSuccess,
		Timestamp:     t1,
	}
	tx2 := models.Transaction{
		TransactionID: "TXN-2222",
		CardNumber:    "4123456789012345",
		Type:          models.TransactionTypeTopup,
		Amount:        200,
		Status:        models.TransactionStatusSuccess,
		Timestamp:     t2,
	}

	if err := store.AddTransaction(tx1); err != nil {
		t.Fatalf("AddTransaction tx1 failed: %v", err)
	}
	if err := store.AddTransaction(tx2); err != nil {
		t.Fatalf("AddTransaction tx2 failed: %v", err)
	}

	history, err := store.GetTransactionsByCard("4123456789012345")
	if err != nil {
		t.Fatalf("GetTransactionsByCard failed: %v", err)
	}
	if len(history) != 2 || history[0].TransactionID != "TXN-2222" || history[1].TransactionID != "TXN-1111" {
		t.Fatalf("expected newest-first [TXN-2222, TXN-1111], got %+v", history)
	}

	// Mutating returned slice must not mutate store state.
	history[0].Amount = 999999
	fresh, err := store.GetTransactionsByCard("4123456789012345")
	if err != nil {
		t.Fatalf("GetTransactionsByCard failed: %v", err)
	}
	if fresh[0].Amount != 200 {
		t.Fatalf("mutating returned history slice modified store: got %d", fresh[0].Amount)
	}
}
