package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"

	pb "gateway/ledger/v1"

	"google.golang.org/grpc/codes"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Handler struct {
	client pb.LedgerServiceClient
}

func NewHandler(client pb.LedgerServiceClient) *Handler {
	return &Handler{client: client}
}

func PingHandler(health healthpb.HealthClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		check, err := health.Check(r.Context(), &healthpb.HealthCheckRequest{})
		if err != nil {
			writeServiceError(w, err)
			return
		}
		if check.Status != healthpb.HealthCheckResponse_SERVING {
			writeJSONError(w, http.StatusInternalServerError, "Ledger unavailable")
			return
		}
		fmt.Fprint(w, "pong")
	}
}

func (h *Handler) TransactionHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	switch r.Method {
	case http.MethodPost:
		var req CreateTransactionRequest
		if !decodeBody(r, &req) {
			writeJSONError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		if _, err := time.Parse(time.DateOnly, req.Date); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		tx, err := h.client.AddTransaction(ctx, CreateTransaction(req))
		if err != nil {
			writeServiceError(w, err)
			return
		}

		response := ToTransactionResponse(tx)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(response)
	case http.MethodGet:
		list, err := h.client.ListTransactions(ctx, &emptypb.Empty{})
		if err != nil {
			writeServiceError(w, err)
			return
		}
		responses := make([]TransactionResponse, 0)
		for _, tx := range list.Transactions {
			response := ToTransactionResponse(tx)
			responses = append(responses, response)
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(responses)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
}

func (h *Handler) BudgetsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	switch r.Method {
	case http.MethodPost:
		var req CreateBudgetRequest
		if !decodeBody(r, &req) {
			writeJSONError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		budget, err := h.client.SetBudget(ctx, CreateBudget(req))
		if err != nil {
			writeServiceError(w, err)
			return
		}

		response := ToBudgetResponse(budget)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(response)
	case http.MethodGet:
		list, err := h.client.ListBudgets(ctx, &emptypb.Empty{})

		if err != nil {
			writeServiceError(w, err)
			return
		}
		responses := make([]BudgetResponse, 0)
		for _, budget := range list.Budgets {
			response := ToBudgetResponse(budget)
			responses = append(responses, response)
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(responses)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
}

func writeTimeout(w http.ResponseWriter) {
	writeJSONError(w, http.StatusGatewayTimeout, "request timeout")
}

func writeServiceError(w http.ResponseWriter, err error) {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		writeTimeout(w)
		return
	}
	st := status.Convert(err)
	switch st.Code() {
	case codes.DeadlineExceeded, codes.Canceled:
		writeTimeout(w)
	case codes.InvalidArgument:
		writeJSONError(w, http.StatusBadRequest, st.Message())
	case codes.Unauthenticated:
		writeJSONError(w, http.StatusUnauthorized, st.Message())
	case codes.AlreadyExists, codes.FailedPrecondition, codes.Aborted:
		writeJSONError(w, http.StatusConflict, st.Message())
	default:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	}
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(
		ErrorResponse{Error: message},
	)
}

func (h *Handler) ReportSummaryHandler(
	w http.ResponseWriter,
	r *http.Request,
) {
	if r.Method != http.MethodGet {
		writeJSONError(
			w,
			http.StatusMethodNotAllowed,
			"method not allowed",
		)
		return
	}

	fromString := r.URL.Query().Get("from")
	toString := r.URL.Query().Get("to")

	from, err := time.Parse("2006-01-02", fromString)
	if err != nil {
		writeJSONError(
			w,
			http.StatusBadRequest,
			"invalid from date",
		)
		return
	}

	to, err := time.Parse("2006-01-02", toString)
	if err != nil {
		writeJSONError(
			w,
			http.StatusBadRequest,
			"invalid to date",
		)
		return
	}

	if from.After(to) {
		writeJSONError(
			w,
			http.StatusBadRequest,
			"from date cannot be after to date",
		)
		return
	}

	details := r.URL.Query().Get("details") == "true"
	report, err := h.client.GetReportSummary(r.Context(), &pb.ReportSummaryRequest{
		From: fromString, To: toString, Details: details,
	})

	if err != nil {
		writeServiceError(w, err)
		return
	}

	w.Header().Set(
		"Content-Type",
		"application/json; charset=utf-8",
	)

	w.WriteHeader(http.StatusOK)

	if details {
		rows := make([]CategorySummary, 0, len(report.Categories))
		for _, c := range report.Categories {
			rows = append(rows, CategorySummary{Category: c.Category, Total: c.Total, Budget: c.Budget, Percent: c.Percent})
		}
		json.NewEncoder(w).Encode(map[string]any{"total": report.Total, "categories": rows})
		return
	}
	result := make([]ReportSummaryItem, 0, len(report.Totals))
	for _, category := range slices.Sorted(maps.Keys(report.Totals)) {
		result = append(result, ReportSummaryItem{Category: category, Total: report.Totals[category]})
	}
	json.NewEncoder(w).Encode(result)
}
