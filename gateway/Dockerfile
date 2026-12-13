FROM golang:1.27.1-alpine AS builder

WORKDIR /src
COPY --from=workspace /go.work /go.work.sum ./
COPY go.mod ./gateway/
COPY --from=workspace /ledger/go.mod /ledger/go.sum ./ledger/
RUN go mod download

COPY *.go ./gateway/
COPY internal ./gateway/internal
COPY --from=workspace /ledger/*.go ./ledger/
COPY --from=workspace /ledger/internal ./ledger/internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway ./gateway

FROM alpine:3.23.3 AS runner

WORKDIR /app
COPY --from=builder /out/gateway ./gateway
USER 65532:65532
EXPOSE 8080
CMD ["./gateway"]
