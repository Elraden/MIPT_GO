package api

import (
	"encoding/json"
	"errors"
	"io"
	"ledger"
	"net/http"
	"strconv"
)

const defaultWorkers = 4

func (h *Handler) BulkTransactionsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	workers := defaultWorkers
	if values, ok := r.URL.Query()["workers"]; ok {
		n, err := strconv.Atoi(values[0])
		if err != nil || len(values) != 1 || n < 1 || n > ledger.MaxImportWorkers {
			writeJSONError(w, http.StatusBadRequest, "workers must be an integer from 1 to "+strconv.Itoa(ledger.MaxImportWorkers))
			return
		}
		workers = n
	}

	var rows []json.RawMessage
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&rows); err != nil || rows == nil || decoder.Decode(&struct{}{}) != io.EOF {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	ctx := r.Context()
	items := make([]ledger.ImportItem, len(rows))
	for i, row := range rows {
		if ctx.Err() != nil {
			writeTimeout(w)
			return
		}
		var req *CreateTransactionRequest
		if err := json.Unmarshal(row, &req); err != nil || req == nil {
			items[i].Err = errors.New("invalid transaction")
			continue
		}
		tx, err := CreateTransaction(*req)
		if err != nil {
			items[i].Err = errors.New("invalid date: expected YYYY-MM-DD")
			continue
		}
		items[i].Transaction = tx
	}

	summary, err := h.svc.ImportTransactions(ctx, items, workers)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(summary)
}
