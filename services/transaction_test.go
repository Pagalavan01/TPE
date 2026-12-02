package services

import (
	"math"
	"sync"
	"sync/atomic"
	"testing"

	"transaction-processing-engine/models"
	"transaction-processing-engine/storage"
	"transaction-processing-engine/utils"
)

func newTestService(t *testing.T) (*TransactionService, *storage.MemoryStore) {
	t.Helper()
	store := storage.NewMemoryStore()
	if err := storage.SeedSampleCards(store); err != nil {
		t.Fatalf("failed to seed sample cards: %v", err)
	}
	return NewTransactionService(store), store
}

func TestProcessTransactionWithdrawSuccess(t *testing.T) {
	svc, store := newTestService(t)

	resp := svc.ProcessTransaction(TransactionRequest{
		CardNumber: "4123456789012345",
		PIN:        "1234",
		Type:       models.TransactionTypeWithdraw,
		Amount:     200,
	})

	if resp.Status != models.TransactionStatusSuccess || resp.RespCode != RespCodeSuccess {
		t.Fatalf("got status=%q respCode=%q message=%q, want SUCCESS/00", resp.Status, resp.RespCode, resp.Message)
	}
	if resp.Balance == nil || *resp.Balance != 800 {
		t.Fatalf("got balance=%v, want 800", resp.Balance)
	}

	card, err := store.GetCard("4123456789012345")
	if err != nil {
		t.Fatalf("GetCard failed: %v", err)
	}
	if card.Balance != 800 {
		t.Fatalf("stored balance = %d, want 800", card.Balance)
	}
}

func TestProcessTransactionTopupSuccess(t *testing.T) {
	svc, store := newTestService(t)

	resp := svc.ProcessTransaction(TransactionRequest{
		CardNumber: "4123456789012345",
		PIN:        "1234",
		Type:       models.TransactionTypeTopup,
		Amount:     500,
	})

	if resp.Status != models.TransactionStatusSuccess || resp.RespCode != RespCodeSuccess {
		t.Fatalf("got status=%q respCode=%q message=%q, want SUCCESS/00", resp.Status, resp.RespCode, resp.Message)
	}
	if resp.Balance == nil || *resp.Balance != 1500 {
		t.Fatalf("got balance=%v, want 1500", resp.Balance)
	}

	card, err := store.GetCard("4123456789012345")
	if err != nil {
		t.Fatalf("GetCard failed: %v", err)
	}
	if card.Balance != 1500 {
		t.Fatalf("stored balance = %d, want 1500", card.Balance)
	}
}

func TestProcessTransactionFailures(t *testing.T) {
	tests := []struct {
		name         string
		req          TransactionRequest
		wantRespCode string
		wantMessage  string
	}{
		{
			name: "invalid card",
			req: TransactionRequest{
				CardNumber: "9999999999999999",
				PIN:        "1234",
				Type:       models.TransactionTypeWithdraw,
				Amount:     100,
			},
			wantRespCode: RespCodeInvalidCard,
			wantMessage:  "Invalid card",
		},
		{
			name: "incorrect PIN",
			req: TransactionRequest{
				CardNumber: "4123456789012345",
				PIN:        "0000",
				Type:       models.TransactionTypeWithdraw,
				Amount:     100,
			},
			wantRespCode: RespCodeInvalidPIN,
			wantMessage:  "Invalid PIN",
		},
		{
			name: "blocked card withdraw",
			req: TransactionRequest{
				CardNumber: "4987654321098765",
				PIN:        "5678",
				Type:       models.TransactionTypeWithdraw,
				Amount:     100,
			},
			wantRespCode: RespCodeCardBlocked,
			wantMessage:  "Card is blocked",
		},
		{
			name: "blocked card topup",
			req: TransactionRequest{
				CardNumber: "4987654321098765",
				PIN:        "5678",
				Type:       models.TransactionTypeTopup,
				Amount:     100,
			},
			wantRespCode: RespCodeCardBlocked,
			wantMessage:  "Card is blocked",
		},
		{
			name: "insufficient balance",
			req: TransactionRequest{
				CardNumber: "4123456789012345",
				PIN:        "1234",
				Type:       models.TransactionTypeWithdraw,
				Amount:     1500,
			},
			wantRespCode: RespCodeInsufficientBalance,
			wantMessage:  "Insufficient balance",
		},
		{
			name: "invalid transaction type",
			req: TransactionRequest{
				CardNumber: "4123456789012345",
				PIN:        "1234",
				Type:       "transfer",
				Amount:     100,
			},
			wantRespCode: RespCodeInvalidTransactionType,
			wantMessage:  "Invalid transaction type",
		},
		{
			name: "zero amount",
			req: TransactionRequest{
				CardNumber: "4123456789012345",
				PIN:        "1234",
				Type:       models.TransactionTypeWithdraw,
				Amount:     0,
			},
			wantRespCode: RespCodeInvalidAmount,
			wantMessage:  "Amount must be greater than zero",
		},
		{
			name: "negative amount",
			req: TransactionRequest{
				CardNumber: "4123456789012345",
				PIN:        "1234",
				Type:       models.TransactionTypeTopup,
				Amount:     -50,
			},
			wantRespCode: RespCodeInvalidAmount,
			wantMessage:  "Amount must be greater than zero",
		},
		{
			name: "balance overflow on topup",
			req: TransactionRequest{
				CardNumber: "4123456789012345",
				PIN:        "1234",
				Type:       models.TransactionTypeTopup,
				Amount:     math.MaxInt64,
			},
			wantRespCode: RespCodeBalanceOverflow,
			wantMessage:  "Balance overflow",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, store := newTestService(t)
			resp := svc.ProcessTransaction(tc.req)

			if resp.Status != models.TransactionStatusFailed {
				t.Fatalf("status = %q, want %q", resp.Status, models.TransactionStatusFailed)
			}
			if resp.RespCode != tc.wantRespCode {
				t.Fatalf("respCode = %q, want %q", resp.RespCode, tc.wantRespCode)
			}
			if resp.Message != tc.wantMessage {
				t.Fatalf("message = %q, want %q", resp.Message, tc.wantMessage)
			}
			if resp.Balance != nil {
				t.Fatalf("expected nil balance on failed transaction, got %d", *resp.Balance)
			}

			// Verify balances were not modified on failed requests.
			card, err := store.GetCard("4123456789012345")
			if err != nil {
				t.Fatalf("GetCard failed: %v", err)
			}
			if card.Balance != 1000 {
				t.Fatalf("card balance mutated to %d on failed transaction", card.Balance)
			}
		})
	}
}

func TestProcessTransactionConcurrentWithdrawals(t *testing.T) {
	store := storage.NewMemoryStore()
	if err := store.AddCard(models.Card{
		CardNumber: "4123456789012345",
		CardHolder: "John Doe",
		PINHash:    utils.HashPIN("1234"),
		Balance:    1000,
		Status:     models.CardStatusActive,
	}); err != nil {
		t.Fatalf("AddCard failed: %v", err)
	}
	svc := NewTransactionService(store)

	const goroutines = 20
	const withdrawAmount = int64(200)

	var successes atomic.Int64
	var insufficient atomic.Int64
	var wg sync.WaitGroup

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp := svc.ProcessTransaction(TransactionRequest{
				CardNumber: "4123456789012345",
				PIN:        "1234",
				Type:       models.TransactionTypeWithdraw,
				Amount:     withdrawAmount,
			})
			switch resp.RespCode {
			case RespCodeSuccess:
				if resp.Balance != nil && *resp.Balance < 0 {
					t.Errorf("observed negative balance: %d", *resp.Balance)
				}
				successes.Add(1)
			case RespCodeInsufficientBalance:
				insufficient.Add(1)
			default:
				t.Errorf("unexpected response code: %q (%s)", resp.RespCode, resp.Message)
			}
		}()
	}

	wg.Wait()

	if successes.Load() != 5 {
		t.Fatalf("successes = %d, want 5", successes.Load())
	}
	if insufficient.Load() != 15 {
		t.Fatalf("insufficient = %d, want 15", insufficient.Load())
	}

	card, err := store.GetCard("4123456789012345")
	if err != nil {
		t.Fatalf("GetCard failed: %v", err)
	}
	if card.Balance != 0 {
		t.Fatalf("final balance = %d, want 0", card.Balance)
	}
}
