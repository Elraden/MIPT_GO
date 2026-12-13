package api

import (
	"io"
	"net/http"

	pb "gateway/ledger/v1"
	"google.golang.org/protobuf/types/known/emptypb"
)

func (h *Handler) ImportCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, 405, "method not allowed")
		return
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSONError(w, 400, "invalid CSV body")
		return
	}
	resp, err := h.client.ImportCSV(r.Context(), &pb.CSVFile{Data: data})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeImportSummary(w, resp)
}

func (h *Handler) ExportCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, 405, "method not allowed")
		return
	}
	resp, err := h.client.ExportCSV(r.Context(), &emptypb.Empty{})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=transactions.csv")
	w.Write(resp.Data)
}
