package service

import (
	"context"
	"errors"
	"ledger/internal/domain"
	"testing"
)

func TestCSV(t *testing.T) {
	ctx := t.Context()
	header := "amount,category,description,date\n"
	rows, err := ReadCSV(ctx, []byte("\ufeff"+header+"1.25,Food,\"Tea, milk\",2026-03-01\nNaN,Food,,2026-03-01\n3,Food,,bad\n3,Food\n"))
	if err != nil || len(rows) != 4 || rows[0].Err != nil || rows[0].Transaction.Amount != 1.25 {
		t.Fatalf("rows: %v, %v", rows, err)
	}
	for i, want := range []string{"invalid amount", "invalid date: expected YYYY-MM-DD", "invalid number of fields"} {
		if issue := rows[i+1].Err; issue == nil || issue.Error() != want {
			t.Errorf("row %d: %v", i+1, issue)
		}
	}
	out, err := WriteCSV(ctx, []domain.Transaction{rows[0].Transaction})
	if err != nil || string(out) != header+"1.25,Food,\"Tea, milk\",2026-03-01\n" {
		t.Fatalf("export: %q, %v", out, err)
	}
	for _, data := range []string{"", "date,amount\n", "date,amount,amount,category\n", header + "\"broken", header + "\xff"} {
		if _, err := ReadCSV(ctx, []byte(data)); !errors.Is(err, ErrCSV) {
			t.Fatalf("invalid CSV %q: %v", data, err)
		}
	}
	if spreadsheetText("=1+1") != "'=1+1" {
		t.Fatal("formula in CSV")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := ReadCSV(cancelled, out); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := WriteCSV(cancelled, []domain.Transaction{{}}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSummarize(t *testing.T) {
	total, rows := Summarize([]domain.ReportSummaryItem{{Category: "Food", Total: 0.1}, {Category: "Bus", Total: 0.2}}, []domain.Budget{{Category: "Food", Limit: 0.3}})
	if total != 0.3 || len(rows) != 2 || *rows[0].Percent != 33.33 || *rows[0].Budget != 0.3 || rows[1].Percent != nil || rows[1].Budget != nil {
		t.Fatalf("unexpected report %v %v", total, rows)
	}
}
