package api

import pb "gateway/ledger/v1"

type CreateTransactionRequest struct {
	Amount      float64 `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

type TransactionResponse struct {
	ID          int     `json:"id"`
	Amount      float64 `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

type CreateBudgetRequest struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

type BudgetResponse struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
	Period   string  `json:"period"`
}

func CreateTransaction(req CreateTransactionRequest) *pb.CreateTransactionRequest {
	return &pb.CreateTransactionRequest{
		Amount: req.Amount, Category: req.Category, Description: req.Description, Date: req.Date,
	}
}

func ToTransactionResponse(tx *pb.Transaction) TransactionResponse {
	return TransactionResponse{
		ID:          int(tx.Id),
		Amount:      tx.Amount,
		Category:    tx.Category,
		Description: tx.Description,
		Date:        tx.Date,
	}
}

func CreateBudget(req CreateBudgetRequest) *pb.CreateBudgetRequest {
	return &pb.CreateBudgetRequest{
		Category: req.Category,
		Limit:    req.Limit,
	}
}

func ToBudgetResponse(b *pb.Budget) BudgetResponse {
	return BudgetResponse{
		Category: b.Category,
		Limit:    b.Limit,
		Period:   b.Period,
	}
}

type ErrorResponse struct {
	Error string `json:"error"`
}

type ReportSummaryItem struct {
	Category string  `json:"category"`
	Total    float64 `json:"total"`
}

type ImportSummary struct {
	Accepted int64         `json:"accepted"`
	Rejected int64         `json:"rejected"`
	Errors   []ImportError `json:"errors"`
}

type ImportError struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

type CategorySummary struct {
	Category string   `json:"category"`
	Total    float64  `json:"total"`
	Budget   *float64 `json:"budget"`
	Percent  *float64 `json:"percent"`
}
