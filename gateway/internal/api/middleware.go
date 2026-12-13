package api

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"time"
)

type bufferedResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (b *bufferedResponse) Header() http.Header {
	return b.header
}

func (b *bufferedResponse) WriteHeader(status int) {
	if b.status == 0 {
		b.status = status
	}
}

func (b *bufferedResponse) Write(data []byte) (int, error) {
	b.WriteHeader(http.StatusOK)
	return b.body.Write(data)
}

func TimeoutMiddleware(next http.Handler, timeout time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		if ctx.Err() != nil {
			writeTimeout(w)
			return
		}

		response := &bufferedResponse{header: make(http.Header)}
		done := make(chan any, 1)
		go func() {
			defer func() { done <- recover() }()
			next.ServeHTTP(response, r.WithContext(ctx))
		}()

		select {
		case <-ctx.Done():
			writeTimeout(w)
		case panicValue := <-done:
			if panicValue != nil {
				panic(panicValue)
			}
			if ctx.Err() != nil {
				writeTimeout(w)
				return
			}
			for key, values := range response.header {
				w.Header()[key] = values
			}
			if response.status != 0 {
				w.WriteHeader(response.status)
			}
			_, _ = response.body.WriteTo(w)
		}
	})
}

func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		duration := time.Since(start)
		log.Printf("%s %s %v", r.Method, r.URL.Path, duration)
	})
}
