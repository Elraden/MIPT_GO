package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ledger/internal/domain"
)

var ErrCSV = errors.New("expected UTF-8 CSV with amount,category,description,date header")

func ReadCSV(ctx context.Context, data []byte) ([]ImportItem, error) {
	if !utf8.Valid(data) {
		return nil, ErrCSV
	}
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		return nil, ErrCSV
	}
	columns := make(map[string]int)
	for i, field := range header {
		name := strings.ToLower(strings.TrimSpace(field))
		if _, ok := columns[name]; ok {
			return nil, ErrCSV
		}
		columns[name] = i
	}
	for _, name := range []string{"amount", "category", "date"} {
		if _, ok := columns[name]; !ok {
			return nil, ErrCSV
		}
	}
	var items []ImportItem
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, ErrCSV
		}
		item := ImportItem{}
		if len(row) != len(header) {
			item.Err = errors.New("invalid number of fields")
		} else {
			amount, parseErr := strconv.ParseFloat(strings.TrimSpace(row[columns["amount"]]), 64)
			date, dateErr := time.Parse(time.DateOnly, strings.TrimSpace(row[columns["date"]]))
			switch {
			case parseErr != nil || math.IsNaN(amount) || math.IsInf(amount, 0):
				item.Err = errors.New("invalid amount")
			case dateErr != nil:
				item.Err = errors.New("invalid date: expected YYYY-MM-DD")
			default:
				item.Transaction = domain.Transaction{Amount: amount, Date: date, Category: strings.TrimSpace(row[columns["category"]])}
				if i, ok := columns["description"]; ok {
					item.Transaction.Description = row[i]
				}
			}
		}
		items = append(items, item)
	}
	return items, nil
}

func spreadsheetText(value string) string {
	if len(value) > 0 && strings.IndexByte("=+-@\t\r\n", value[0]) >= 0 {
		return "'" + value
	}
	return value
}

func WriteCSV(ctx context.Context, transactions []domain.Transaction) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write([]string{"amount", "category", "description", "date"}); err != nil {
		return nil, err
	}
	for _, tx := range transactions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := w.Write([]string{strconv.FormatFloat(tx.Amount, 'f', 2, 64), spreadsheetText(tx.Category), spreadsheetText(tx.Description), tx.Date.Format(time.DateOnly)}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}
