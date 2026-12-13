FROM golang:1.27.1-alpine AS builder

WORKDIR /src/ledger
COPY auth/go.mod auth/go.sum /src/auth/
COPY ledger/go.mod ledger/go.sum ./
RUN go mod download

COPY auth/token /src/auth/token
COPY ledger/ledger ./ledger
COPY ledger/cmd/ledger ./cmd/ledger
COPY ledger/*.go ./
COPY ledger/internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ledger ./cmd/ledger

FROM alpine:3.23.3 AS runner

WORKDIR /app
COPY --from=builder /out/ledger ./ledger
USER 65532:65532
EXPOSE 50051
CMD ["./ledger"]
