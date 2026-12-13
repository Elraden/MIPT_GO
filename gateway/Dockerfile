FROM golang:1.27.1-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY *.go ./
COPY internal ./internal
COPY ledger ./ledger
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway .

FROM alpine:3.23.3 AS runner

WORKDIR /app
COPY --from=builder /out/gateway ./gateway
USER 65532:65532
EXPOSE 8080
CMD ["./gateway"]
