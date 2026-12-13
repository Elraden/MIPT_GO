package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pb "gateway/ledger/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
)

func assertJSONResponse(t *testing.T, rec *httptest.ResponseRecorder, wantError string) {
	t.Helper()
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("unexpected Content-Type %q", got)
	}
	if !json.Valid(rec.Body.Bytes()) {
		t.Fatalf("invalid JSON response: %s", rec.Body.String())
	}
	if rec.Code >= 400 {
		var result ErrorResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Error == "" {
			t.Fatalf("expected JSON error, got %s", rec.Body.String())
		}
		if wantError != "" && result.Error != wantError {
			t.Errorf("got error %q, want %q", result.Error, wantError)
		}
	}
}

func TestTransactionHandler(t *testing.T) {
	validBody := `{
        "amount": 1000,
        "category": "Food",
        "description": "Test transaction",
        "date": "2026-12-01"
    }`

	tests := []struct {
		name      string
		method    string
		body      string
		service   *fakeService
		wantCode  int
		wantCalls int
		wantError string
	}{
		{
			name:      "create transaction",
			method:    http.MethodPost,
			body:      validBody,
			service:   &fakeService{},
			wantCode:  http.StatusCreated,
			wantCalls: 1,
		},
		{
			name:      "invalid JSON",
			method:    http.MethodPost,
			body:      `invalid json`,
			wantError: "invalid request body",
			service:   &fakeService{},
			wantCode:  http.StatusBadRequest,
		},
		{
			name:   "invalid date",
			method: http.MethodPost,
			body: `{
                "amount": 1000,
                "category": "Food",
                "date": "invalid"
            }`,
			service:  &fakeService{},
			wantCode: http.StatusBadRequest,
		},
		{
			name:   "invalid transaction",
			method: http.MethodPost,
			body:   validBody,
			service: &fakeService{
				addTxErr: status.Error(codes.InvalidArgument, "amount must be > 0"),
			},
			wantError: "amount must be > 0",
			wantCode:  http.StatusBadRequest,
			wantCalls: 1,
		},
		{
			name:   "budget exceeded",
			method: http.MethodPost,
			body:   validBody,
			service: &fakeService{
				addTxErr: status.Error(codes.FailedPrecondition, "budget exceeded"),
			},
			wantError: "budget exceeded",
			wantCode:  http.StatusConflict,
			wantCalls: 1,
		},
		{
			name:   "service error",
			method: http.MethodPost,
			body:   validBody,
			service: &fakeService{
				addTxErr: errors.New("service error"),
			},
			wantCode:  http.StatusInternalServerError,
			wantCalls: 1,
		},
		{
			name:     "method not allowed",
			method:   http.MethodDelete,
			service:  &fakeService{},
			wantCode: http.StatusMethodNotAllowed,
		},
	}

	for _, tt := range tests {
		tt := tt

		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			handler := NewHandler(tt.service)

			req := httptest.NewRequest(
				tt.method,
				"/api/transactions",
				strings.NewReader(tt.body),
			)

			req.Header.Set("Content-Type", "application/json")

			recorder := httptest.NewRecorder()

			handler.TransactionHandler(recorder, req)

			if recorder.Code != tt.wantCode {
				t.Errorf(
					"expected status %d, got %d: %s",
					tt.wantCode,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if tt.service.addTxCalls != tt.wantCalls {
				t.Errorf(
					"expected %d service calls, got %d",
					tt.wantCalls,
					tt.service.addTxCalls,
				)
			}

			assertJSONResponse(t, recorder, tt.wantError)

			if tt.wantCode == http.StatusCreated {
				var result TransactionResponse

				if err := json.Unmarshal(
					recorder.Body.Bytes(),
					&result,
				); err != nil {
					t.Fatalf("failed to decode response: %v", err)
				}

				if len(tt.service.transactions) != 1 {
					t.Fatal("expected 1 saved transaction")
				}

				expected := ToTransactionResponse(
					tt.service.transactions[0],
				)

				expectedJSON, err := json.Marshal(expected)
				if err != nil {
					t.Fatal(err)
				}

				actualJSON, err := json.Marshal(result)
				if err != nil {
					t.Fatal(err)
				}

				if string(expectedJSON) != string(actualJSON) {
					t.Errorf(
						"expected response %s, got %s",
						expectedJSON,
						actualJSON,
					)
				}

				saved := tt.service.transactions[0]

				if saved.Id == 0 ||
					saved.Amount != 1000 ||
					saved.Category != "Food" {
					t.Errorf("unexpected transaction: %v", saved)
				}
			}
		})
	}
}

func TestListTransactionsHandler(t *testing.T) {
	svc := &fakeService{
		transactions: []*pb.Transaction{
			{
				Id:          1,
				Amount:      1000,
				Category:    "Food",
				Description: "Test transaction",
				Date:        "2026-12-01",
			},
		},
	}

	handler := NewHandler(svc)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/transactions",
		nil,
	)

	recorder := httptest.NewRecorder()

	handler.TransactionHandler(recorder, req)
	assertJSONResponse(t, recorder, "")

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}

	var result []TransactionResponse

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&result,
	); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(result) != 1 {
		t.Errorf("expected 1 transaction, got %d", len(result))
	}

	if svc.listTxCalls != 1 {
		t.Errorf("expected 1 service call, got %d", svc.listTxCalls)
	}
}

func TestBudgetsHandler(t *testing.T) {
	validBody := `{
        "category": "Food",
        "limit": 5000,
        "period": "monthly"
    }`

	tests := []struct {
		name      string
		method    string
		body      string
		service   *fakeService
		wantCode  int
		wantCalls int
		wantError string
	}{
		{
			name:      "create budget",
			method:    http.MethodPost,
			body:      validBody,
			service:   &fakeService{},
			wantCode:  http.StatusCreated,
			wantCalls: 1,
		},
		{
			name:      "invalid JSON",
			method:    http.MethodPost,
			body:      `invalid json`,
			wantError: "invalid request body",
			service:   &fakeService{},
			wantCode:  http.StatusBadRequest,
		},
		{
			name:   "invalid budget",
			method: http.MethodPost,
			body:   validBody,
			service: &fakeService{
				setBudgetErr: status.Error(codes.InvalidArgument, "budget limit must be > 0"),
			},
			wantError: "budget limit must be > 0",
			wantCode:  http.StatusBadRequest,
			wantCalls: 1,
		},
		{
			name:   "service error",
			method: http.MethodPost,
			body:   validBody,
			service: &fakeService{
				setBudgetErr: errors.New("service error"),
			},
			wantCode:  http.StatusInternalServerError,
			wantCalls: 1,
		},
		{
			name:     "method not allowed",
			method:   http.MethodDelete,
			service:  &fakeService{},
			wantCode: http.StatusMethodNotAllowed,
		},
	}

	for _, tt := range tests {
		tt := tt

		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			handler := NewHandler(tt.service)

			req := httptest.NewRequest(
				tt.method,
				"/api/budgets",
				strings.NewReader(tt.body),
			)

			req.Header.Set("Content-Type", "application/json")

			recorder := httptest.NewRecorder()

			handler.BudgetsHandler(recorder, req)

			if recorder.Code != tt.wantCode {
				t.Errorf(
					"expected status %d, got %d: %s",
					tt.wantCode,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if tt.service.setBudgetCalls != tt.wantCalls {
				t.Errorf(
					"expected %d service calls, got %d",
					tt.wantCalls,
					tt.service.setBudgetCalls,
				)
			}

			assertJSONResponse(t, recorder, tt.wantError)

			if tt.wantCode == http.StatusCreated {
				if len(tt.service.budgets) != 1 {
					t.Fatal("expected 1 saved budget")
				}

				budget := tt.service.budgets[0]

				if budget.Category != "Food" ||
					budget.Limit != 5000 {
					t.Errorf("unexpected budget: %v", budget)
				}
			}
		})
	}
}

func TestListBudgetsHandler(t *testing.T) {
	svc := &fakeService{
		budgets: []*pb.Budget{
			{
				Category: "Food",
				Limit:    5000,
			},
		},
	}

	handler := NewHandler(svc)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/budgets",
		nil,
	)

	recorder := httptest.NewRecorder()

	handler.BudgetsHandler(recorder, req)
	assertJSONResponse(t, recorder, "")

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}

	var result []BudgetResponse

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&result,
	); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(result) != 1 {
		t.Errorf("expected 1 budget, got %d", len(result))
	}

	if svc.listBudgetCalls != 1 {
		t.Errorf(
			"expected 1 service call, got %d",
			svc.listBudgetCalls,
		)
	}
}

func TestReportSummaryHandler(t *testing.T) {
	tests := []struct {
		name      string
		method    string
		query     string
		service   *fakeService
		wantCode  int
		wantCalls int
		wantError string
	}{
		{
			name:   "valid report",
			method: http.MethodGet,
			query:  "?from=2026-12-01&to=2026-12-31",
			service: &fakeService{
				report: map[string]float64{"Food": 5000},
			},
			wantCode:  http.StatusOK,
			wantCalls: 1,
		},
		{
			name:      "invalid from date",
			method:    http.MethodGet,
			query:     "?from=invalid&to=2026-12-31",
			wantError: "invalid from date",
			service:   &fakeService{},
			wantCode:  http.StatusBadRequest,
		},
		{
			name:      "invalid to date",
			method:    http.MethodGet,
			query:     "?from=2026-12-01&to=invalid",
			wantError: "invalid to date",
			service:   &fakeService{},
			wantCode:  http.StatusBadRequest,
		},
		{
			name:     "missing dates",
			method:   http.MethodGet,
			service:  &fakeService{},
			wantCode: http.StatusBadRequest,
		},
		{
			name:      "invalid date range",
			method:    http.MethodGet,
			query:     "?from=2026-12-31&to=2026-12-01",
			wantError: "from date cannot be after to date",
			service:   &fakeService{},
			wantCode:  http.StatusBadRequest,
		},
		{
			name:      "wrapped timeout",
			method:    http.MethodGet,
			query:     "?from=2026-12-01&to=2026-12-31",
			service:   &fakeService{reportErr: fmt.Errorf("query: %w", context.DeadlineExceeded)},
			wantCode:  http.StatusGatewayTimeout,
			wantCalls: 1,
			wantError: "request timeout",
		},
		{
			name:      "cancelled",
			method:    http.MethodGet,
			query:     "?from=2026-12-01&to=2026-12-31",
			service:   &fakeService{reportErr: context.Canceled},
			wantCode:  http.StatusGatewayTimeout,
			wantCalls: 1,
			wantError: "request timeout",
		},
		{
			name:   "service error",
			method: http.MethodGet,
			query:  "?from=2026-12-01&to=2026-12-31",
			service: &fakeService{
				reportErr: errors.New("service error"),
			},
			wantCode:  http.StatusInternalServerError,
			wantCalls: 1,
		},
		{
			name:     "method not allowed",
			method:   http.MethodPost,
			service:  &fakeService{},
			wantCode: http.StatusMethodNotAllowed,
		},
	}

	for _, tt := range tests {
		tt := tt

		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			handler := NewHandler(tt.service)

			req := httptest.NewRequest(
				tt.method,
				"/api/reports/summary"+tt.query,
				nil,
			)

			recorder := httptest.NewRecorder()

			handler.ReportSummaryHandler(recorder, req)

			if recorder.Code != tt.wantCode {
				t.Errorf(
					"expected status %d, got %d: %s",
					tt.wantCode,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if tt.service.reportCalls != tt.wantCalls {
				t.Errorf(
					"expected %d service calls, got %d",
					tt.wantCalls,
					tt.service.reportCalls,
				)
			}

			assertJSONResponse(t, recorder, tt.wantError)

			if tt.wantCode == http.StatusOK {
				var result []ReportSummaryItem

				if err := json.Unmarshal(
					recorder.Body.Bytes(),
					&result,
				); err != nil {
					t.Fatalf("failed to decode report: %v", err)
				}

				if len(result) != 1 {
					t.Fatalf(
						"expected 1 report item, got %d",
						len(result),
					)
				}

				if result[0].Category != "Food" ||
					result[0].Total != 5000 {
					t.Errorf("unexpected report: %v", result)
				}

				if tt.service.reportFrom !=
					"2026-12-01" {
					t.Error("unexpected from date")
				}

				if tt.service.reportTo !=
					"2026-12-31" {
					t.Error("unexpected to date")
				}
			}
		})
	}
}

func TestListHandlersServiceError(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		service *fakeService
		handler func(*Handler) http.HandlerFunc
	}{
		{
			name: "transactions service error",
			path: "/api/transactions",
			service: &fakeService{
				listTxErr: status.Error(codes.Unavailable, "transport is closing"),
			},
			handler: func(h *Handler) http.HandlerFunc {
				return h.TransactionHandler
			},
		},
		{
			name: "budgets service error",
			path: "/api/budgets",
			service: &fakeService{
				listBudgetsErr: status.Error(codes.Internal, "database unavailable"),
			},
			handler: func(h *Handler) http.HandlerFunc {
				return h.BudgetsHandler
			},
		},
	}

	for _, tt := range tests {
		tt := tt

		t.Run(tt.name, func(t *testing.T) {
			handler := NewHandler(tt.service)

			req := httptest.NewRequest(
				http.MethodGet,
				tt.path,
				nil,
			)

			recorder := httptest.NewRecorder()

			tt.handler(handler)(recorder, req)
			assertJSONResponse(t, recorder, "internal server error")

			if recorder.Code != http.StatusInternalServerError {
				t.Errorf(
					"expected status 500, got %d",
					recorder.Code,
				)
			}
		})
	}
}

type fakeHealthClient struct {
	healthpb.HealthClient
	state healthpb.HealthCheckResponse_ServingStatus
	err   error
}

func (c fakeHealthClient) Check(ctx context.Context, req *healthpb.HealthCheckRequest, opts ...grpc.CallOption) (*healthpb.HealthCheckResponse, error) {
	return &healthpb.HealthCheckResponse{Status: c.state}, c.err
}

func TestPing(t *testing.T) {
	for _, tt := range []struct {
		method string
		client fakeHealthClient
		code   int
	}{
		{http.MethodGet, fakeHealthClient{state: healthpb.HealthCheckResponse_SERVING}, 200},
		{http.MethodGet, fakeHealthClient{state: healthpb.HealthCheckResponse_NOT_SERVING}, 500},
		{http.MethodGet, fakeHealthClient{err: status.Error(codes.DeadlineExceeded, "deadline")}, 504},
		{http.MethodPost, fakeHealthClient{}, 405},
	} {
		rec := httptest.NewRecorder()
		PingHandler(tt.client)(rec, httptest.NewRequest(tt.method, "/ping", nil))
		if rec.Code != tt.code || (tt.code == 200 && rec.Body.String() != "pong") {
			t.Errorf("unexpected ping: %d %s", rec.Code, rec.Body.String())
		}
	}
}

func TestReportJSON(t *testing.T) {
	for _, tt := range []struct {
		totals map[string]float64
		want   string
	}{
		{nil, "[]"},
		{map[string]float64{"Transport": 0, "Food": 10.25}, `[{"category":"Food","total":10.25},{"category":"Transport","total":0}]`},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/reports/summary?from=2026-11-01&to=2026-11-30", nil)
		NewHandler(&fakeService{report: tt.totals}).ReportSummaryHandler(rec, req)
		if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != tt.want {
			t.Errorf("unexpected report: %d %s", rec.Code, rec.Body.String())
		}
	}
}

func TestGRPCStatusMapping(t *testing.T) {
	for _, tt := range []struct {
		code       codes.Code
		httpStatus int
		message    string
	}{
		{codes.InvalidArgument, 400, "bad input"},
		{codes.FailedPrecondition, 409, "budget exceeded"},
		{codes.Aborted, 409, "budget exceeded"},
		{codes.DeadlineExceeded, 504, "request timeout"},
		{codes.Canceled, 504, "request timeout"},
		{codes.Internal, 500, "internal server error"},
		{codes.Unavailable, 500, "internal server error"},
	} {
		t.Run(tt.code.String(), func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeServiceError(rec, status.Error(tt.code, tt.message))
			if rec.Code != tt.httpStatus {
				t.Fatalf("got %d, want %d", rec.Code, tt.httpStatus)
			}
			assertJSONResponse(t, rec, tt.message)
		})
	}
}
