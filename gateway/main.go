package main

import (
	"context"
	"fmt"
	"gateway/internal/api"
	"ledger"
	"log"
	"net/http"
	"time"
)

const requestTimeout = 2 * time.Second

func main() {
	ctx := context.Background()

	svc, cleanup, err := ledger.NewService(ctx)
	if err != nil {
		log.Fatalf("failed to initialize service: %v", err)
	}

	defer cleanup()

	log.Println("Ledger service initialized successfully")

	mux := http.NewServeMux()
	apiHandler := api.NewHandler(svc)

	mux.HandleFunc("/ping", pingHandler)
	mux.HandleFunc("/api/transactions", apiHandler.TransactionHandler)
	mux.HandleFunc("/api/transactions/bulk", apiHandler.BulkTransactionsHandler)
	mux.HandleFunc("/api/budgets", apiHandler.BudgetsHandler)
	mux.HandleFunc("/api/reports/summary", apiHandler.ReportSummaryHandler)

	handler := api.TimeoutMiddleware(mux, requestTimeout)
	handler = api.LoggingMiddleware(handler)

	log.Println("Gateway started on port 8080")
	if err := http.ListenAndServe(":8080", handler); err != nil {
		fmt.Println("Ошибка запуска сервера:", err)
	}
}

func pingHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	fmt.Fprint(w, "pong")
}
