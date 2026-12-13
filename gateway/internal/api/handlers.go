package api

import (
	"encoding/json"
	"errors"
	"ledger"
	"net/http"
	"time"
)

type Handler struct {
	svc ledger.Service
}

func NewHandler(svc ledger.Service) *Handler {
	return &Handler{
		svc: svc,
	}
}

func (h *Handler) TransactionHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	switch r.Method {
	case http.MethodPost:
		var req CreateTransactionRequest
		decoder := json.NewDecoder(r.Body)
		err := decoder.Decode(&req)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		tx, err := CreateTransaction(req)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		tx, err = h.svc.AddTransaction(ctx, tx)
		if err != nil {
			switch {
			case errors.Is(err, ledger.ErrInvalidInput):
				writeJSONError(w, http.StatusBadRequest, err.Error())
			case errors.Is(err, ledger.ErrBudgetExceeded):
				writeJSONError(w, http.StatusConflict, err.Error())
			default:
				writeJSONError(w, http.StatusInternalServerError, err.Error())
			}

			return
		}

		response := ToTransactionResponse(tx)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(response)
	case http.MethodGet:
		transactions, err := h.svc.ListTransactions(ctx)
		if err != nil {
			writeJSONError(
				w,
				http.StatusInternalServerError,
				err.Error(),
			)
			return
		}
		responses := make([]TransactionResponse, 0)
		for _, tx := range transactions {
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
		decoder := json.NewDecoder(r.Body)
		err := decoder.Decode(&req)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		budget := CreateBudget(req)

		err = h.svc.SetBudget(ctx, budget)

		if err != nil {
			if errors.Is(err, ledger.ErrInvalidInput) {
				writeJSONError(w, http.StatusBadRequest, err.Error())
			} else {
				writeJSONError(w, http.StatusInternalServerError, err.Error())
			}

			return
		}

		response := ToBudgetResponse(budget)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(response)
	case http.MethodGet:
		budgets, err := h.svc.ListBudgets(ctx)

		if err != nil {
			writeJSONError(
				w,
				http.StatusInternalServerError,
				err.Error(),
			)
			return
		}
		responses := make([]BudgetResponse, 0)
		for _, budget := range budgets {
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

	result, err := h.svc.GetReportSummary(
		r.Context(),
		from,
		to,
	)

	if err != nil {
		writeJSONError(
			w,
			http.StatusInternalServerError,
			err.Error(),
		)
		return
	}

	w.Header().Set(
		"Content-Type",
		"application/json; charset=utf-8",
	)

	w.WriteHeader(http.StatusOK)

	json.NewEncoder(w).Encode(result)
}
