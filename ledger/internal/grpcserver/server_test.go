package grpcserver

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"ledger/internal/domain"
	"ledger/internal/service"
	pb "ledger/ledger/v1"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRPCError(t *testing.T) {
	for _, tt := range []struct {
		err     error
		code    codes.Code
		message string
	}{
		{domain.Transaction{}.Validate(), codes.InvalidArgument, "amount must be > 0"},
		{domain.ErrBudgetExceeded, codes.FailedPrecondition, "budget exceeded"},
		{context.Canceled, codes.Canceled, "context canceled"},
		{fmt.Errorf("query: %w", context.DeadlineExceeded), codes.DeadlineExceeded, "query: context deadline exceeded"},
		{errors.New("database details"), codes.Internal, "internal server error"},
	} {
		st := status.Convert(rpcError(tt.err))
		if st.Code() != tt.code || st.Message() != tt.message {
			t.Errorf("%v: got %v", tt.err, st)
		}
	}
}

type reportService struct {
	service.Service
	ctx      context.Context
	from, to time.Time
}

func (s *reportService) GetReportSummary(ctx context.Context, from, to time.Time) ([]domain.ReportSummaryItem, error) {
	s.ctx, s.from, s.to = ctx, from, to
	return []domain.ReportSummaryItem{{Category: "Food", Total: 10.25}, {Category: "Transport", Total: 80}}, nil
}

func TestReportSummary(t *testing.T) {
	svc := &reportService{}
	server := New(svc)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	for _, req := range []*pb.ReportSummaryRequest{
		{From: "invalid", To: "2026-11-30"},
		{From: "2026-11-01", To: "2026-11-31"},
		{From: "2026-11-30", To: "2026-11-01"},
	} {
		_, err := server.GetReportSummary(ctx, req)
		if status.Code(err) != codes.InvalidArgument || svc.ctx != nil {
			t.Fatalf("invalid range %v: %v", req, err)
		}
	}

	req := &pb.ReportSummaryRequest{From: "2026-11-01", To: "2026-11-30"}
	resp, err := server.GetReportSummary(ctx, req)
	if err != nil || len(resp.Totals) != 2 || resp.Totals["Food"] != 10.25 || resp.Totals["Transport"] != 80 {
		t.Fatalf("unexpected report: %v, %v", resp, err)
	}
	if svc.ctx != ctx || svc.from.Format(time.DateOnly) != req.From || svc.to.Format(time.DateOnly) != req.To {
		t.Fatal("wrong context or date range")
	}
}

func TestImportValidation(t *testing.T) {
	server := New(service.NewLedgerService(nil, nil, nil, nil, nil, nil))
	ctx := t.Context()
	_, err := server.AddTransaction(ctx, &pb.CreateTransactionRequest{Date: "bad"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid date: %v", err)
	}
	req := &pb.ImportTransactionsRequest{Items: []*pb.ImportItem{
		{},
		{Transaction: &pb.CreateTransactionRequest{Date: "bad"}},
		{Transaction: &pb.CreateTransactionRequest{Date: "2026-11-01"}},
	}}
	_, err = server.ImportTransactions(ctx, req)
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid workers: %v", err)
	}
	req.Workers = 2
	resp, err := server.ImportTransactions(ctx, req)
	if err != nil || resp.Accepted != 0 || resp.Rejected != 3 || len(resp.Errors) != 3 {
		t.Fatalf("unexpected import: %v, %v", resp, err)
	}
	for i, message := range []string{"invalid transaction", "invalid date: expected YYYY-MM-DD", "amount must be > 0"} {
		if issue := resp.Errors[i]; issue.Index != int32(i) || issue.Error != message {
			t.Fatalf("unexpected issue %d: %v", i, issue)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := server.ImportTransactions(cancelled, req); status.Code(err) != codes.Canceled {
		t.Fatalf("cancelled import: %v", err)
	}
}
