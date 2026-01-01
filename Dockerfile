FROM golang:1.23-alpine AS builder

WORKDIR /app
COPY . .
RUN go mod download
RUN go build -o api ./cmd

FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /root/

# Copy binary
COPY --from=builder /app/api .

# Copy migrations from root
COPY --from=builder /app/migrations ./migrations

# Copy seeds from builder
COPY --from=builder /app/internal/seeds ./internal/seeds

EXPOSE 8000
CMD ["./api"]
