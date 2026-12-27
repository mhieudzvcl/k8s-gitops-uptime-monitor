# Stage 1: Build static Go binary
FROM golang:1.25-alpine AS builder
WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata
COPY go.mod ./
COPY . .
RUN go mod tidy && go mod download
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/probe-worker ./cmd/worker

# Stage 2: Minimal Distroless Runtime (Non-root, no shell)
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app

COPY --from=builder /out/probe-worker /app/probe-worker

USER nonroot:nonroot
EXPOSE 8081
ENTRYPOINT ["/app/probe-worker"]
