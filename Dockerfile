FROM golang:1.24-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
# -trimpath keeps local file system paths out of the binary.
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/wallet-core ./cmd/wallet-core

FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -H -u 10001 wallet

COPY --from=builder /out/wallet-core /usr/local/bin/wallet-core

USER wallet
EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/wallet-core"]
