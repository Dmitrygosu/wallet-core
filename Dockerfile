# Build Stage
FROM golang:1.22-alpine AS builder

WORKDIR /app

# Install build dependencies
RUN apk add --no-cache make git

# Copy dependency definitions
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build binary
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/wallet-core ./cmd/wallet-core

# Final Stage
FROM alpine:3.19

WORKDIR /app

# Install runtime dependencies (e.g. migrations tools, ca-certificates)
RUN apk add --no-cache ca-certificates tzdata

# Copy binary from builder
COPY --from=builder /bin/wallet-core /app/wallet-core
COPY --from=builder /app/migrations ./migrations

# Expose port
EXPOSE 8080

# Run
CMD ["/app/wallet-core"]
