package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"ledger"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBudgetIntegration(t *testing.T) {
	dsn := os.Getenv("LEDGER_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set LEDGER_TEST_DATABASE_URL to use a migrated test database")
	}
	t.Setenv("DATABASE_URL", dsn)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	var handlers [2]*Handler
	for i := range handlers {
		svc, cleanup, err := ledger.NewService(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(cleanup)
		handlers[i] = NewHandler(svc)
	}

	request := func(handler http.HandlerFunc, path, body string) *httptest.ResponseRecorder {
		method := http.MethodPost
		if body == "" {
			method = http.MethodGet
		}
		req := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler(rec, req)
		return rec
	}
	check := func(rec *httptest.ResponseRecorder, status int, message string) {
		t.Helper()
		if rec.Code != status {
			t.Fatalf("want HTTP %d, got %d: %s", status, rec.Code, rec.Body.String())
		}
		assertJSONResponse(t, rec, message)
	}
	category := "test-" + rand.Text()
	budget := func(limit string) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"category":%q,"limit":%s}`, category, limit)
		return request(handlers[0].BudgetsHandler, "/api/budgets", body)
	}
	expense := func(h *Handler, amount string) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"category":%q,"amount":%s,"date":"2026-11-02"}`, category, amount)
		return request(h.TransactionHandler, "/api/transactions", body)
	}

	check(budget("0"), 400, "budget limit must be > 0")
	check(expense(handlers[0], "0"), 400, "amount must be > 0")
	check(budget("0.30"), 201, "")
	check(expense(handlers[0], "0.10"), 201, "")
	check(expense(handlers[1], "0.20"), 201, "")
	check(expense(handlers[0], "0.01"), 409, "budget exceeded")
	check(budget("100.30"), 201, "")

	const attempts = 16
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, attempts)
	for i := range attempts {
		go func() {
			<-start
			results <- expense(handlers[i%len(handlers)], "60")
		}()
	}
	close(start)
	created := 0
	for range attempts {
		rec := <-results
		if rec.Code == http.StatusCreated {
			created++
			check(rec, 201, "")
		} else {
			check(rec, 409, "budget exceeded")
		}
	}
	if created != 1 {
		t.Fatalf("expected one successful concurrent expense, got %d", created)
	}

	rec := request(handlers[0].TransactionHandler, "/api/transactions", "")
	check(rec, 200, "")
	var list []TransactionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	var amounts []float64
	for _, tx := range list {
		if tx.Category == category {
			amounts = append(amounts, tx.Amount)
		}
	}
	if len(amounts) != 3 || amounts[0] != 60 || amounts[1] != 0.20 || amounts[2] != 0.10 {
		t.Errorf("unexpected saved amounts: %v", amounts)
	}
}
