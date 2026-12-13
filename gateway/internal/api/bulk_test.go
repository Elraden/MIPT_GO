package api

import (
	"context"
	"encoding/json"
	"ledger"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBulkTransactionsHandler(t *testing.T) {
	body := `[
		{"amount":3.50,"category":"Food","description":"Lunch","date":"2026-11-02"},
		{"amount":1,"category":"Food","date":"bad"},
		{"amount":"wrong"},
		null,
		{"amount":2,"category":"Transport","date":"2026-11-03"}
	]`
	svc := &fakeService{importSummary: ledger.ImportSummary{
		Accepted: 2,
		Rejected: 3,
		Errors: []ledger.ImportError{
			{Index: 1, Error: "invalid date: expected YYYY-MM-DD"},
			{Index: 2, Error: "invalid transaction"},
			{Index: 3, Error: "invalid transaction"},
		},
	}}
	req := httptest.NewRequest(http.MethodPost, "/api/transactions/bulk?workers=2", strings.NewReader(body))
	rec := httptest.NewRecorder()
	NewHandler(svc).BulkTransactionsHandler(rec, req)
	if rec.Code != http.StatusOK || svc.importWorkers != 2 || len(svc.importItems) != 5 {
		t.Fatalf("unexpected import: %d, %+v", rec.Code, svc)
	}
	assertJSONResponse(t, rec, "")
	first := svc.importItems[0].Transaction
	if first.Amount != 3.5 || first.Category != "Food" || first.Description != "Lunch" ||
		first.Date.Format("2006-01-02") != "2026-11-02" || svc.importItems[4].Transaction.Category != "Transport" {
		t.Fatalf("unexpected transactions: %+v", svc.importItems)
	}
	for _, issue := range svc.importSummary.Errors {
		if err := svc.importItems[issue.Index].Err; err == nil || err.Error() != issue.Error {
			t.Errorf("item %d: %v", issue.Index, err)
		}
	}
	var response struct {
		Accepted int
		Rejected int
		Errors   []struct {
			Index int
			Error string
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil ||
		response.Accepted != 2 || response.Rejected != 3 || len(response.Errors) != 3 ||
		response.Errors[2].Index != 3 || response.Errors[2].Error != "invalid transaction" {
		t.Fatalf("unexpected response: %s", rec.Body.String())
	}
}

func TestBulkRequestValidation(t *testing.T) {
	for _, tt := range []struct {
		method, query, body string
		status              int
	}{
		{"GET", "", "", 405},
		{"POST", "", "[", 400},
		{"POST", "", "{}", 400},
		{"POST", "", "null", 400},
		{"POST", "", "[] []", 400},
		{"POST", "?workers=", "[]", 400},
		{"POST", "?workers=foo", "[]", 400},
		{"POST", "?workers=0", "[]", 400},
		{"POST", "?workers=-2", "[]", 400},
		{"POST", "?workers=65", "[]", 400},
		{"POST", "?workers=1&workers=2", "[]", 400},
	} {
		t.Run(tt.method+tt.query+tt.body, func(t *testing.T) {
			svc := &fakeService{}
			req := httptest.NewRequest(tt.method, "/api/transactions/bulk"+tt.query, strings.NewReader(tt.body))
			rec := httptest.NewRecorder()
			NewHandler(svc).BulkTransactionsHandler(rec, req)
			if rec.Code != tt.status || svc.importWorkers != 0 {
				t.Fatalf("unexpected response: %d %s", rec.Code, rec.Body.String())
			}
			assertJSONResponse(t, rec, "")
		})
	}
}

func TestBulkDefaultWorkersAndTimeout(t *testing.T) {
	for _, err := range []error{nil, context.DeadlineExceeded, context.Canceled} {
		svc := &fakeService{importErr: err, importSummary: ledger.ImportSummary{Errors: []ledger.ImportError{}}}
		req := httptest.NewRequest(http.MethodPost, "/api/transactions/bulk", strings.NewReader("[]"))
		rec := httptest.NewRecorder()
		NewHandler(svc).BulkTransactionsHandler(rec, req)
		if svc.importWorkers != 4 {
			t.Errorf("got %d workers", svc.importWorkers)
		}
		if err == nil {
			if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"accepted":0,"rejected":0,"errors":[]}` {
				t.Errorf("unexpected empty response: %d %s", rec.Code, rec.Body.String())
			}
		} else {
			if rec.Code != http.StatusGatewayTimeout {
				t.Errorf("expected 504, got %d", rec.Code)
			}
			assertJSONResponse(t, rec, "request timeout")
		}
	}
}
