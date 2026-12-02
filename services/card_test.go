package services

import (
	"strings"
	"sync"
	"testing"
	"time"

	"transaction-processing-engine/models"
	"transaction-processing-engine/storage"
)

func TestTransactionLoggingSuccessAndFailure(t *testing.T) {
	svc, store := newTestService(t)

	// 1. Successful withdrawal
	resp := svc.ProcessTransaction(TransactionRequest{
		CardNumber: "4123456789012345",
		PIN:        "1234",
		Type:       models.TransactionTypeWithdraw,
		Amount:     200,
	})
	if resp.RespCode != RespCodeSuccess {
		t.Fatalf("withdraw failed: %+v", resp)
	}

	// 2. Failed withdrawal (invalid PIN)
	resp = svc.ProcessTransaction(TransactionRequest{
		CardNumber: "4123456789012345",
		PIN:        "9999",
		Type:       models.TransactionTypeWithdraw,
		Amount:     100,
	})
	if resp.RespCode != RespCodeInvalidPIN {
		t.Fatalf("expected RespCodeInvalidPIN, got %+v", resp)
	}

	// 3. Successful topup
	resp = svc.ProcessTransaction(TransactionRequest{
		CardNumber: "4123456789012345",
		PIN:        "1234",
		Type:       models.TransactionTypeTopup,
		Amount:     500,
	})
	if resp.RespCode != RespCodeSuccess {
		t.Fatalf("topup failed: %+v", resp)
	}

	// 4. Failed transaction on nonexistent card (must still log in memory store)
	resp = svc.ProcessTransaction(TransactionRequest{
		CardNumber: "9999999999999999",
		PIN:        "1234",
		Type:       models.TransactionTypeWithdraw,
		Amount:     50,
	})
	if resp.RespCode != RespCodeInvalidCard {
		t.Fatalf("expected RespCodeInvalidCard, got %+v", resp)
	}

	// 5. Failed transaction on blocked card
	resp = svc.ProcessTransaction(TransactionRequest{
		CardNumber: "4987654321098765",
		PIN:        "5678",
		Type:       models.TransactionTypeTopup,
		Amount:     100,
	})
	if resp.RespCode != RespCodeCardBlocked {
		t.Fatalf("expected RespCodeCardBlocked, got %+v", resp)
	}

	// Verify balance retrieval on active card
	bal, errResp := svc.GetBalance("4123456789012345")
	if errResp != nil {
		t.Fatalf("GetBalance failed: %+v", errResp)
	}
	if bal.Balance != 1300 || bal.Currency != "INR" {
		t.Fatalf("unexpected balance response: %+v", bal)
	}

	// Verify history ordering (newest first), IST timestamps, unique IDs, and failure reasons
	hist, errResp := svc.GetTransactionHistory("4123456789012345")
	if errResp != nil {
		t.Fatalf("GetTransactionHistory failed: %+v", errResp)
	}
	if len(hist.Transactions) != 3 {
		t.Fatalf("expected 3 transactions, got %d", len(hist.Transactions))
	}

	seenIDs := make(map[string]struct{}, 3)
	for _, tx := range hist.Transactions {
		if !strings.HasPrefix(tx.TransactionID, "TXN-") {
			t.Fatalf("expected TXN- prefix, got %q", tx.TransactionID)
		}
		if _, dup := seenIDs[tx.TransactionID]; dup {
			t.Fatalf("duplicate transaction ID %q", tx.TransactionID)
		}
		seenIDs[tx.TransactionID] = struct{}{}

		if !strings.HasSuffix(tx.Timestamp.Format(time.RFC3339), "+05:30") {
			t.Fatalf("expected IST (+05:30) timestamp, got %q", tx.Timestamp.Format(time.RFC3339))
		}
	}

	if hist.Transactions[0].Type != models.TransactionTypeTopup || hist.Transactions[0].Status != models.TransactionStatusSuccess || hist.Transactions[0].FailureReason != "" {
		t.Fatalf("unexpected newest transaction: %+v", hist.Transactions[0])
	}
	if hist.Transactions[1].Status != models.TransactionStatusFailed || hist.Transactions[1].FailureReason != "Invalid PIN" {
		t.Fatalf("unexpected middle failed transaction: %+v", hist.Transactions[1])
	}
	if hist.Transactions[2].Type != models.TransactionTypeWithdraw || hist.Transactions[2].Status != models.TransactionStatusSuccess || hist.Transactions[2].FailureReason != "" {
		t.Fatalf("unexpected oldest transaction: %+v", hist.Transactions[2])
	}

	// Verify nonexistent card balance & history errors
	if _, errResp := svc.GetBalance("9999999999999999"); errResp == nil || errResp.RespCode != RespCodeInvalidCard {
		t.Fatalf("expected RespCodeInvalidCard from GetBalance, got %+v", errResp)
	}
	if _, errResp := svc.GetTransactionHistory("9999999999999999"); errResp == nil || errResp.RespCode != RespCodeInvalidCard {
		t.Fatalf("expected RespCodeInvalidCard from GetTransactionHistory, got %+v", errResp)
	}

	// Verify blocked card logged its failed attempt
	blockedHist, errResp := svc.GetTransactionHistory("4987654321098765")
	if errResp != nil || len(blockedHist.Transactions) != 1 || blockedHist.Transactions[0].FailureReason != "Card is blocked" {
		t.Fatalf("unexpected blocked card history: %+v err=%+v", blockedHist, errResp)
	}

	// Verify card record for nonexistent card was never created in store
	if _, err := store.GetCard("9999999999999999"); err != storage.ErrCardNotFound {
		t.Fatalf("nonexistent card should not exist in card map, got err=%v", err)
	}
}

func TestConcurrentTransactionsAndHistoryConsistency(t *testing.T) {
	svc, _ := newTestService(t)
	const workers = 15

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			svc.ProcessTransaction(TransactionRequest{
				CardNumber: "4123456789012345",
				PIN:        "1234",
				Type:       models.TransactionTypeWithdraw,
				Amount:     200,
			})
		}()
	}
	wg.Wait()

	bal, errResp := svc.GetBalance("4123456789012345")
	if errResp != nil {
		t.Fatalf("GetBalance failed: %+v", errResp)
	}
	if bal.Balance != 0 {
		t.Fatalf("balance = %d, want 0", bal.Balance)
	}

	hist, errResp := svc.GetTransactionHistory("4123456789012345")
	if errResp != nil {
		t.Fatalf("GetTransactionHistory failed: %+v", errResp)
	}
	if len(hist.Transactions) != workers {
		t.Fatalf("expected %d logged transactions, got %d", workers, len(hist.Transactions))
	}

	var successCount, failCount int
	for _, tx := range hist.Transactions {
		switch tx.Status {
		case models.TransactionStatusSuccess:
			successCount++
		case models.TransactionStatusFailed:
			failCount++
		}
	}
	if successCount != 5 || failCount != 10 {
		t.Fatalf("successCount=%d failCount=%d, want 5 and 10", successCount, failCount)
	}
}
