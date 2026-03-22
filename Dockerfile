FROM golang:1.22-alpine AS builder

WORKDIR /app

COPY go.mod ./
COPY go.sum* ./

COPY . .
RUN go mod tidy

RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /bloom-service ./cmd/bloom-service
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /plain-service ./cmd/plain-service
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /benchmark ./cmd/benchmark

FROM alpine:3.19

RUN apk add --no-cache ca-certificates

COPY --from=builder /bloom-service /bloom-service
COPY --from=builder /plain-service /plain-service
COPY --from=builder /benchmark /benchmark
