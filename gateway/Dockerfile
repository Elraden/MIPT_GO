FROM golang:1.27.1-alpine AS builder

WORKDIR /src/gateway
COPY auth/go.mod auth/go.sum /src/auth/
COPY gateway/go.mod gateway/go.sum ./
RUN go mod download

COPY auth/token /src/auth/token
COPY auth/auth /src/auth/auth
COPY gateway/ledger ./ledger
COPY gateway/*.go ./
COPY gateway/internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway .

FROM alpine:3.23.3 AS runner

WORKDIR /app
COPY --from=builder /out/gateway ./gateway
USER 65532:65532
EXPOSE 8080
CMD ["./gateway"]
