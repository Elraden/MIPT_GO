package api

import (
	"context"

	pb "gateway/ledger/v1"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

type fakeService struct {
	pb.LedgerServiceClient
	budgets         []*pb.Budget
	transactions    []*pb.Transaction
	report          map[string]float64
	setBudgetErr    error
	listBudgetsErr  error
	addTxErr        error
	listTxErr       error
	reportErr       error
	setBudgetCalls  int
	listBudgetCalls int
	addTxCalls      int
	listTxCalls     int
	reportCalls     int
	reportFrom      string
	reportTo        string
	importItems     []*pb.ImportItem
	importWorkers   int32
	importSummary   *pb.ImportSummary
	importErr       error
}

var _ pb.LedgerServiceClient = (*fakeService)(nil)

func (s *fakeService) ImportTransactions(ctx context.Context, req *pb.ImportTransactionsRequest, opts ...grpc.CallOption) (*pb.ImportSummary, error) {
	s.importItems = req.Items
	s.importWorkers = req.Workers
	return s.importSummary, s.importErr
}

func (s *fakeService) SetBudget(ctx context.Context, req *pb.CreateBudgetRequest, opts ...grpc.CallOption) (*pb.Budget, error) {
	s.setBudgetCalls++
	if s.setBudgetErr != nil {
		return nil, s.setBudgetErr
	}
	budget := &pb.Budget{Category: req.Category, Limit: req.Limit}
	s.budgets = append(s.budgets, budget)
	return budget, nil
}

func (s *fakeService) ListBudgets(ctx context.Context, req *emptypb.Empty, opts ...grpc.CallOption) (*pb.ListBudgetsResponse, error) {
	s.listBudgetCalls++
	return &pb.ListBudgetsResponse{Budgets: s.budgets}, s.listBudgetsErr
}

func (s *fakeService) AddTransaction(ctx context.Context, req *pb.CreateTransactionRequest, opts ...grpc.CallOption) (*pb.Transaction, error) {
	s.addTxCalls++
	if s.addTxErr != nil {
		return nil, s.addTxErr
	}
	tx := &pb.Transaction{
		Id: int64(len(s.transactions) + 1), Amount: req.Amount, Category: req.Category,
		Description: req.Description, Date: req.Date,
	}
	s.transactions = append(s.transactions, tx)
	return tx, nil
}

func (s *fakeService) ListTransactions(ctx context.Context, req *emptypb.Empty, opts ...grpc.CallOption) (*pb.ListTransactionsResponse, error) {
	s.listTxCalls++
	return &pb.ListTransactionsResponse{Transactions: s.transactions}, s.listTxErr
}

func (s *fakeService) GetReportSummary(ctx context.Context, req *pb.ReportSummaryRequest, opts ...grpc.CallOption) (*pb.ReportSummaryResponse, error) {
	s.reportCalls++
	s.reportFrom = req.From
	s.reportTo = req.To
	return &pb.ReportSummaryResponse{Totals: s.report}, s.reportErr
}
