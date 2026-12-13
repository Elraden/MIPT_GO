FROM golang:1.27.1-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY *.go ./
COPY internal ./internal
COPY ledger ./ledger
COPY cmd/ledger ./cmd/ledger
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ledger ./cmd/ledger

FROM alpine:3.23.3 AS runner

WORKDIR /app
COPY --from=builder /out/ledger ./ledger
USER 65532:65532
EXPOSE 50051
CMD ["./ledger"]
