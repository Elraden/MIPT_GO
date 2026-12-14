package api

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestFinanceIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	base := os.Getenv("GATEWAY_TEST_URL")
	if base == "" {
		t.Fatal("GATEWAY_TEST_URL is required")
	}
	client := &http.Client{Timeout: 10 * time.Second}
	request := func(token, path, body string, want int) []byte {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		req, err := http.NewRequestWithContext(t.Context(), method, base+"/api/"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if strings.HasSuffix(path, ".csv") {
			req.Header.Set("Content-Type", "text/csv")
		} else {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != want {
			t.Fatalf("%s: expected %d, got %d (%v)", path, want, resp.StatusCode, err)
		}
		return bytes.TrimSpace(data)
	}
	account := func() string {
		t.Helper()
		credentials := fmt.Sprintf(`{"email":"%s@example.org","password":"%s"}`, rand.Text(), rand.Text())
		request("", "auth/register", credentials, 201)
		request("", "auth/register", credentials, 409)
		var result struct {
			Token string `json:"access_token"`
		}
		if err := json.Unmarshal(request("", "auth/login", credentials, 200), &result); err != nil || result.Token == "" {
			t.Fatal("login failed")
		}
		return result.Token
	}
	for _, path := range []string{"transactions", "transactions/bulk", "transactions/import.csv", "transactions/export.csv", "reports/summary", "budgets"} {
		request("", path, "", 401)
	}
	a, b := account(), account()
	request(a, "budgets", `{"category":"Food","limit":50}`, 201)
	request(a, "budgets", `{"category":"Food","limit":100}`, 201)
	if string(request(b, "budgets", "", 200)) != "[]" {
		t.Fatal("budget shared between users")
	}
	request(b, "budgets", `{"category":"Food","limit":10}`, 201)
	path := "reports/summary?from=2026-11-01&to=2026-11-30"
	request(a, "transactions", `{"category":"Food","amount":40.1,"date":"2026-11-02"}`, 201)
	request(a, "transactions", `{"category":"Food","amount":60,"date":"2026-11-02"}`, 409)
	first := request(a, path, "", 200)
	if !bytes.Equal(first, request(a, path, "", 200)) || string(request(b, path, "", 200)) != "[]" || string(request(b, "transactions", "", 200)) != "[]" {
		t.Fatal("inconsistent cache or data leak")
	}
	csv := "amount,category,description,date\n9.90,Food,\"Tea, milk\",2026-11-02\n60,Food,over,2026-11-02\nabc,Food,error,2026-11-02\n"
	var summary ImportSummary
	if err := json.Unmarshal(request(a, "transactions/import.csv", csv, 200), &summary); err != nil || summary.Accepted != 1 || summary.Rejected != 2 || len(summary.Errors) != 2 || summary.Errors[0].Index != 1 || summary.Errors[1].Index != 2 {
		t.Fatalf("import: %+v", summary)
	}
	if !bytes.Contains(request(a, "transactions/export.csv", "", 200), []byte(`"Tea, milk"`)) || bytes.Contains(request(b, "transactions/export.csv", "", 200), []byte("Food")) {
		t.Fatal("incorrect export")
	}
	var report struct {
		Total      float64
		Categories []CategorySummary
	}
	if err := json.Unmarshal(request(a, path+"&details=true", "", 200), &report); err != nil || report.Total != 50 || len(report.Categories) != 1 || report.Categories[0].Percent == nil || *report.Categories[0].Percent != 50 {
		t.Fatalf("report: %+v", report)
	}
}
