package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
)

func TestTimeoutMiddlewareSuccess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var ctx context.Context
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx = r.Context()
			w.Header().Set("X-Test", "ok")
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte("saved"))
		})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		TimeoutMiddleware(next, 2*time.Second).ServeHTTP(rec, req)
		if deadline, ok := ctx.Deadline(); !ok || deadline.Sub(start) != 2*time.Second {
			t.Errorf("unexpected deadline %v", deadline)
		}
		if ctx.Err() != context.Canceled {
			t.Error("request context was not released")
		}
		if rec.Code != 201 || rec.Header().Get("X-Test") != "ok" || rec.Body.String() != "saved" {
			t.Errorf("unexpected response: %v", rec)
		}
	})
}

func TestTimeoutMiddlewareDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Partial", "true")
			w.Write([]byte("partial"))
			<-r.Context().Done()
			time.Sleep(time.Second)
			w.Write([]byte("late"))
		})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		start := time.Now()
		TimeoutMiddleware(next, 50*time.Millisecond).ServeHTTP(rec, req)
		if elapsed := time.Since(start); elapsed != 50*time.Millisecond {
			t.Fatalf("unexpected duration %v", elapsed)
		}
		time.Sleep(2 * time.Second)
		if rec.Code != 504 || rec.Header().Get("X-Partial") != "" {
			t.Fatalf("unexpected timeout response: %v", rec)
		}
		assertJSONResponse(t, rec, "request timeout")
	})
}

func TestTimeoutMiddlewareCancelledParent(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("handler ran after cancellation")
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	TimeoutMiddleware(next, time.Second).ServeHTTP(rec, req)
	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("got status %d", rec.Code)
	}
	assertJSONResponse(t, rec, "request timeout")
}

func TestTimeoutMiddlewarePanic(t *testing.T) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	})
	defer func() {
		if recover() != http.ErrAbortHandler {
			t.Error("handler panic was not propagated")
		}
	}()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	TimeoutMiddleware(next, time.Second).ServeHTTP(httptest.NewRecorder(), req)
}
