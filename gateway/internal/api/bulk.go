package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	pb "gateway/ledger/v1"
)

const defaultWorkers = 4
const maxImportWorkers = 64

func (h *Handler) BulkTransactionsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	workers := defaultWorkers
	if values, ok := r.URL.Query()["workers"]; ok {
		n, err := strconv.Atoi(values[0])
		if err != nil || len(values) != 1 || n < 1 || n > maxImportWorkers {
			writeJSONError(w, http.StatusBadRequest, "workers must be an integer from 1 to "+strconv.Itoa(maxImportWorkers))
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
	items := make([]*pb.ImportItem, len(rows))
	for i, row := range rows {
		if ctx.Err() != nil {
			writeTimeout(w)
			return
		}
		items[i] = &pb.ImportItem{}
		var req *CreateTransactionRequest
		if err := json.Unmarshal(row, &req); err == nil && req != nil {
			items[i].Transaction = CreateTransaction(*req)
		}
	}

	resp, err := h.client.ImportTransactions(ctx, &pb.ImportTransactionsRequest{
		Items: items, Workers: int32(workers),
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeImportSummary(w, resp)
}

func writeImportSummary(w http.ResponseWriter, resp *pb.ImportSummary) {
	summary := ImportSummary{
		Accepted: resp.Accepted, Rejected: resp.Rejected,
		Errors: make([]ImportError, len(resp.Errors)),
	}
	for i, issue := range resp.Errors {
		summary.Errors[i] = ImportError{Index: int(issue.Index), Error: issue.Error}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(summary)
}
