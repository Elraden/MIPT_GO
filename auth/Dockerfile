FROM golang:1.27.1-alpine AS builder

WORKDIR /src/auth
COPY auth/go.mod auth/go.sum ./
RUN go mod download

COPY auth/auth ./auth
COPY auth/token ./token
COPY auth/*.go ./
COPY auth/internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/auth .

FROM alpine:3.23.3 AS runner

WORKDIR /app
COPY --from=builder /out/auth ./auth
USER 65532:65532
EXPOSE 50052
CMD ["./auth"]
