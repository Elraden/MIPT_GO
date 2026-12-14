package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	pb "gateway/ledger/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/emptypb"
)

func testClient(t *testing.T) pb.LedgerServiceClient {
	t.Helper()

	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	addr := os.Getenv("LEDGER_TEST_ADDR")
	if addr == "" {
		t.Fatal("LEDGER_TEST_ADDR is required")
	}

	if os.Getenv("LEDGER_TEST_TOKEN") == "" {
		t.Fatal("LEDGER_TEST_TOKEN is required")
	}
	conn, err := grpc.NewClient("passthrough:///"+addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return pb.NewLedgerServiceClient(conn)
}

func TestBulkIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+os.Getenv("LEDGER_TEST_TOKEN"))
	svc := testClient(t)
	category := "bulk-" + rand.Text()
	if _, err := svc.SetBudget(ctx, &pb.CreateBudgetRequest{Category: category, Limit: 0.30}); err != nil {
		t.Fatal(err)
	}
	row := fmt.Sprintf(`{"category":%q,"amount":0.10,"date":"2026-11-02"}`, category)
	body := "[" + strings.Repeat(row+",", 8) + `{"date":"bad"}]`
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/transactions/bulk?workers=8", strings.NewReader(body))
	rec := httptest.NewRecorder()
	NewHandler(svc).BulkTransactionsHandler(rec, req)
	var summary ImportSummary
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &summary) != nil ||
		summary.Accepted != 3 || summary.Rejected != 6 || len(summary.Errors) != 6 {
		t.Fatalf("unexpected bulk response: %d %s", rec.Code, rec.Body.String())
	}
	last := -1
	for i, issue := range summary.Errors {
		if issue.Index <= last || (i < 5 && issue.Error != "budget exceeded") {
			t.Fatalf("unexpected failure: %+v", issue)
		}
		last = issue.Index
	}
	if last != 8 || summary.Errors[5].Error != "invalid date: expected YYYY-MM-DD" {
		t.Fatalf("unexpected date error: %+v", summary.Errors[5])
	}
	saved, err := svc.ListTransactions(ctx, &emptypb.Empty{})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, tx := range saved.Transactions {
		if tx.Category == category {
			count++
		}
	}
	if count != 3 {
		t.Errorf("expected 3 saved transactions, got %d", count)
	}
}

func TestBudgetIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+os.Getenv("LEDGER_TEST_TOKEN"))

	var handlers [2]*Handler
	for i := range handlers {
		handlers[i] = NewHandler(testClient(t))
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
