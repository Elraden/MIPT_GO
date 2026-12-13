package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	pb "gateway/ledger/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type csvClient struct {
	pb.LedgerServiceClient
	data []byte
	err  error
}

func (c *csvClient) ImportCSV(ctx context.Context, req *pb.CSVFile, opts ...grpc.CallOption) (*pb.ImportSummary, error) {
	c.data = req.Data
	return &pb.ImportSummary{Accepted: 1}, c.err
}

func (c *csvClient) ExportCSV(ctx context.Context, req *emptypb.Empty, opts ...grpc.CallOption) (*pb.CSVFile, error) {
	return &pb.CSVFile{Data: c.data}, c.err
}

func (c *csvClient) GetReportSummary(ctx context.Context, req *pb.ReportSummaryRequest, opts ...grpc.CallOption) (*pb.ReportSummaryResponse, error) {
	if !req.Details {
		return nil, status.Error(codes.InvalidArgument, "missing details")
	}
	limit, percent := 10.0, 50.0
	return &pb.ReportSummaryResponse{Total: 5, Categories: []*pb.CategorySummary{{Category: "Bus", Total: 5, Budget: &limit, Percent: &percent}}}, nil
}

func TestCSVHandlers(t *testing.T) {
	const data = "amount,category,date\n5,Bus,2026-11-03\n"
	c := &csvClient{}
	h := NewHandler(c)
	w := httptest.NewRecorder()
	h.ImportCSV(w, httptest.NewRequest("POST", "/", strings.NewReader(data)))
	if w.Code != 200 || string(c.data) != data || strings.TrimSpace(w.Body.String()) != `{"accepted":1,"rejected":0,"errors":[]}` {
		t.Fatal(w.Body.String())
	}
	w = httptest.NewRecorder()
	h.ExportCSV(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 || w.Body.String() != data || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/csv") {
		t.Fatal(w.Body.String())
	}
	w = httptest.NewRecorder()
	h.ReportSummaryHandler(w, httptest.NewRequest("GET", "/?from=2026-11-01&to=2026-11-30&details=true", nil))
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"categories":[{"category":"Bus","total":5,"budget":10,"percent":50}],"total":5}` {
		t.Fatal(w.Body.String())
	}
	c.err = status.Error(codes.InvalidArgument, "bad CSV")
	w = httptest.NewRecorder()
	h.ImportCSV(w, httptest.NewRequest("POST", "/", strings.NewReader("bad")))
	if w.Code != 400 {
		t.Fatalf("expected 400, got %d", w.Code)
	}
	assertJSONResponse(t, w, "bad CSV")
}
