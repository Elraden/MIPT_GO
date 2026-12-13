package api

import (
	"encoding/json"
	"io"
	"net/http"

	pb "cashcraft/auth/auth/v1"
	"cashcraft/auth/token"
	"google.golang.org/grpc/metadata"
)

func RequireToken(key token.Key, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		if _, err := key.Verify(header); err != nil || len(r.Header.Values("Authorization")) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeJSONError(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}
		ctx := metadata.AppendToOutgoingContext(r.Context(), "authorization", header)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func decodeBody(r *http.Request, dst any) bool {
	decoder := json.NewDecoder(r.Body)
	return decoder.Decode(dst) == nil && decoder.Decode(&struct{}{}) == io.EOF
}

func AuthHandler(client pb.AuthServiceClient, register bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSONError(w, 405, "method not allowed")
			return
		}
		var req pb.Credentials
		if !decodeBody(r, &req) {
			writeJSONError(w, 400, "invalid request body")
			return
		}
		method, code := client.Login, http.StatusOK
		if register {
			method, code = client.Register, http.StatusCreated
		}
		result, err := method(r.Context(), &req)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(map[string]any{"access_token": result.AccessToken, "token_type": "Bearer", "expires_in": result.ExpiresIn})
	}
}
