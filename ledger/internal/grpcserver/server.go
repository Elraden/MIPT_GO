package grpcserver

import (
	"context"
	"errors"
	"log"
	"time"

	"ledger/internal/domain"
	"ledger/internal/service"
	pb "ledger/ledger/v1"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Server struct {
	pb.UnimplementedLedgerServiceServer
	svc service.Service
}

func New(svc service.Service) *Server {
	return &Server{svc: svc}
}

func rpcError(err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return status.FromContextError(err).Err()
	case errors.Is(err, domain.ErrInvalidInput), errors.Is(err, service.ErrCSV):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrBudgetExceeded):
		return status.Error(codes.FailedPrecondition, err.Error())
	default:
		log.Printf("Ledger error: %v", err)
		return status.Error(codes.Internal, "internal server error")
	}
}

func transaction(req *pb.CreateTransactionRequest) (domain.Transaction, error) {
	date, err := time.Parse(time.DateOnly, req.Date)
	if err != nil {
		return domain.Transaction{}, errors.New("invalid date: expected YYYY-MM-DD")
	}
	return domain.Transaction{
		Amount: req.Amount, Category: req.Category, Description: req.Description, Date: date,
	}, nil
}

func transactionResponse(tx domain.Transaction) *pb.Transaction {
	return &pb.Transaction{
		Id: int64(tx.ID), Amount: tx.Amount, Category: tx.Category,
		Description: tx.Description, Date: tx.Date.Format(time.DateOnly),
	}
}

func (s *Server) AddTransaction(ctx context.Context, req *pb.CreateTransactionRequest) (*pb.Transaction, error) {
	tx, err := transaction(req)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	saved, err := s.svc.AddTransaction(ctx, tx)
	if err != nil {
		return nil, rpcError(err)
	}
	return transactionResponse(saved), nil
}

func (s *Server) ListTransactions(ctx context.Context, _ *emptypb.Empty) (*pb.ListTransactionsResponse, error) {
	list, err := s.svc.ListTransactions(ctx)
	if err != nil {
		return nil, rpcError(err)
	}
	resp := &pb.ListTransactionsResponse{Transactions: make([]*pb.Transaction, len(list))}
	for i, tx := range list {
		resp.Transactions[i] = transactionResponse(tx)
	}
	return resp, nil
}

func budgetResponse(b domain.Budget) *pb.Budget {
	return &pb.Budget{Category: b.Category, Limit: b.Limit, Period: b.Period}
}

func (s *Server) SetBudget(ctx context.Context, req *pb.CreateBudgetRequest) (*pb.Budget, error) {
	budget := domain.Budget{Category: req.Category, Limit: req.Limit}
	if err := s.svc.SetBudget(ctx, budget); err != nil {
		return nil, rpcError(err)
	}
	return budgetResponse(budget), nil
}

func (s *Server) ListBudgets(ctx context.Context, _ *emptypb.Empty) (*pb.ListBudgetsResponse, error) {
	list, err := s.svc.ListBudgets(ctx)
	if err != nil {
		return nil, rpcError(err)
	}
	resp := &pb.ListBudgetsResponse{Budgets: make([]*pb.Budget, len(list))}
	for i, b := range list {
		resp.Budgets[i] = budgetResponse(b)
	}
	return resp, nil
}

func (s *Server) GetReportSummary(ctx context.Context, req *pb.ReportSummaryRequest) (*pb.ReportSummaryResponse, error) {
	from, err := time.Parse(time.DateOnly, req.From)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid from date")
	}
	to, err := time.Parse(time.DateOnly, req.To)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid to date")
	}
	if from.After(to) {
		return nil, status.Error(codes.InvalidArgument, "from date cannot be after to date")
	}
	items, err := s.svc.GetReportSummary(ctx, from, to)
	if err != nil {
		return nil, rpcError(err)
	}
	totals := make(map[string]float64, len(items))
	for _, item := range items {
		totals[item.Category] = item.Total
	}
	resp := &pb.ReportSummaryResponse{Totals: totals}
	if req.Details {
		budgets, err := s.svc.ListBudgets(ctx)
		if err != nil {
			return nil, rpcError(err)
		}
		total, categories := service.Summarize(items, budgets)
		resp.Total = total
		for _, row := range categories {
			resp.Categories = append(resp.Categories, &pb.CategorySummary{Category: row.Category, Total: row.Total, Budget: row.Budget, Percent: row.Percent})
		}
	}
	return resp, nil
}

func (s *Server) ImportTransactions(ctx context.Context, req *pb.ImportTransactionsRequest) (*pb.ImportSummary, error) {
	items := make([]service.ImportItem, len(req.Items))
	for i, item := range req.Items {
		if err := ctx.Err(); err != nil {
			return nil, rpcError(err)
		}
		if item.GetTransaction() == nil {
			items[i].Err = errors.New("invalid transaction")
			continue
		}
		items[i].Transaction, items[i].Err = transaction(item.Transaction)
	}
	return s.importItems(ctx, items, int(req.Workers))
}

func (s *Server) ImportCSV(ctx context.Context, req *pb.CSVFile) (*pb.ImportSummary, error) {
	items, err := service.ReadCSV(ctx, req.Data)
	if err != nil {
		return nil, rpcError(err)
	}
	return s.importItems(ctx, items, 4)
}

func (s *Server) ExportCSV(ctx context.Context, _ *emptypb.Empty) (*pb.CSVFile, error) {
	tx, err := s.svc.ListTransactions(ctx)
	if err != nil {
		return nil, rpcError(err)
	}
	data, err := service.WriteCSV(ctx, tx)
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.CSVFile{Data: data}, nil
}

func (s *Server) importItems(ctx context.Context, items []service.ImportItem, workers int) (*pb.ImportSummary, error) {
	summary, err := s.svc.ImportTransactions(ctx, items, workers)
	if err != nil {
		return nil, rpcError(err)
	}
	resp := &pb.ImportSummary{
		Accepted: summary.Accepted, Rejected: summary.Rejected,
		Errors: make([]*pb.ImportError, len(summary.Errors)),
	}
	for i, issue := range summary.Errors {
		resp.Errors[i] = &pb.ImportError{Index: int32(issue.Index), Error: issue.Error}
	}
	return resp, nil
}
