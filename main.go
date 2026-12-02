package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"transaction-processing-engine/handlers"
	"transaction-processing-engine/services"
	"transaction-processing-engine/storage"
)

type healthResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}

	payload, err := json.Marshal(healthResponse{
		Status:  "OK",
		Message: "Transaction Processing Engine is running",
	})
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(payload); err != nil {
		log.Printf("failed to write health response: %v", err)
	}
}

func main() {
	store := storage.NewMemoryStore()
	if err := storage.SeedSampleCards(store); err != nil {
		log.Fatalf("failed to seed sample cards: %v", err)
	}
	log.Printf("Initialized in-memory card store with %d sample cards", len(store.GetAllCards()))

	txService := services.NewTransactionService(store)
	txHandler := handlers.NewTransactionHandler(txService)
	cardHandler := handlers.NewCardHandler(txService)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthHandler)
	mux.HandleFunc("/api/transaction", txHandler.HandleTransaction)
	mux.HandleFunc("/api/card/balance/{cardNumber}", cardHandler.HandleBalance)
	mux.HandleFunc("/api/card/balance/", cardHandler.HandleBalance)
	mux.HandleFunc("/api/card/transactions/{cardNumber}", cardHandler.HandleTransactionHistory)
	mux.HandleFunc("/api/card/transactions/", cardHandler.HandleTransactionHistory)

	srv := &http.Server{
		Addr:              ":8080",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Println("Transaction Processing Engine listening on :8080")
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server failed to start: %v", err)
	}
}
