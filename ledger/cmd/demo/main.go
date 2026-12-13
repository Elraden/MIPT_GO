package main

import (
	"bufio"
	"context"
	"fmt"
	"ledger"
	"log"
	"os"
	"time"

	"cashcraft/auth/token"
	"ledger/internal/domain"
)

func main() {
	key, err := token.FromEnv()
	if err != nil {
		log.Fatal(err)
	}
	id, err := key.Verify("Bearer " + os.Getenv("DEMO_TOKEN"))
	if err != nil {
		log.Fatal("set DEMO_TOKEN to a valid access token")
	}
	ctx := domain.WithOwner(context.Background(), id)

	svc, cleanup, err := ledger.NewService(ctx)
	if err != nil {
		log.Fatalf("failed to initialize service: %v", err)
	}

	defer cleanup()

	file, err := os.Open("budgets.json")
	if err != nil {
		fmt.Println("failed to open budgets file:", err)
		return
	}
	defer file.Close()

	reader := bufio.NewReader(file)
	err = ledger.LoadBudgets(ctx, reader, svc)
	if err != nil {
		fmt.Println("Error:", err)
		return
	}

	budgetList, err := svc.ListBudgets(ctx)

	if err != nil {
		fmt.Println("Failed to load budgets:", err)
		return
	}

	for _, budget := range budgetList {
		fmt.Printf("%s | %.2f | %s\n",
			budget.Category,
			budget.Limit,
			budget.Period,
		)
	}

	tx1 := ledger.Transaction{
		Amount:      1000,
		Category:    "Food",
		Description: "Покупка еды в Пятерочке",
		Date:        time.Now(),
	}

	tx2 := ledger.Transaction{
		Amount:      80,
		Category:    "Transport",
		Description: "Оплата поездки в автобусе",
		Date:        time.Now(),
	}

	tx3 := ledger.Transaction{
		Amount:      50000,
		Category:    "Education",
		Description: "Оплата семестра обучения",
		Date:        time.Now(),
	}

	educationBudget := ledger.Budget{
		Category: "Education",
		Limit:    40000,
	}

	if err := svc.SetBudget(ctx, educationBudget); err != nil {
		fmt.Println("Error:", err)
		return
	}

	tx4 := ledger.Transaction{
		Category:    "Food",
		Description: "Покупка еды в Магните",
		Date:        time.Now(),
	}

	_, err = svc.AddTransaction(ctx, tx1)
	if err != nil {
		fmt.Println("Error:", err)
	}

	_, err = svc.AddTransaction(ctx, tx2)
	if err != nil {
		fmt.Println("Error:", err)
	}

	_, err = svc.AddTransaction(ctx, tx3)
	if err != nil {
		fmt.Println("Error:", err)
	}

	_, err = svc.AddTransaction(ctx, tx4)
	if err != nil {
		fmt.Println("Error:", err)
	}

	transactionList, err := svc.ListTransactions(ctx)
	if err != nil {
		fmt.Println("Failed to load transactions:", err)
		return
	}

	for _, tx := range transactionList {
		fmt.Printf("%d | %.2f | %s | %s | %v\n",
			tx.ID,
			tx.Amount,
			tx.Category,
			tx.Description,
			tx.Date.Format("2006-01-02"))
	}

	err = ledger.CheckValid(tx1)
	if err != nil {
		fmt.Println("Error:", err)
	} else {
		fmt.Println("Transaction is valid")
	}

	err = ledger.CheckValid(educationBudget)
	if err != nil {
		fmt.Println("Error:", err)
	} else {
		fmt.Println("Budget is valid")
	}

}
