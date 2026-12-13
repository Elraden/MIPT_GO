package ledger

import (
	"context"
	"ledger/internal/cache/rediscache"
	"ledger/internal/repository/pg"
	"ledger/internal/service"
)

func NewService(ctx context.Context) (Service, func(), error) {
	db, err := openDB(ctx)
	if err != nil {
		return nil, nil, err
	}

	client, err := openRedis(ctx)
	if err != nil {
		db.Close()
		return nil, nil, err
	}

	budgetsRepo := pg.NewBudgetRepository(db)
	transactionsRepo := pg.NewTransactionRepository(db)

	reportsRepo := pg.NewReportRepository(db)
	reportsCache := rediscache.NewListCache[ReportSummaryItem](client)
	budgetsCache := rediscache.NewListCache[Budget](client)

	ledgerService := service.NewLedgerService(
		budgetsRepo, transactionsRepo, pg.NewCategoryWriter(db), reportsRepo, reportsCache, budgetsCache,
	)

	cleanup := func() {
		client.Close()
		db.Close()
	}

	return ledgerService, cleanup, nil
}
