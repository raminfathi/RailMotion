# Stage 1: Build static Go binary
FROM golang:1.22-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /railmotion-server ./cmd/server

# Stage 2: Minimal runtime image
FROM alpine:3.20

RUN apk --no-cache add ca-certificates wget
WORKDIR /app
COPY --from=builder /railmotion-server /app/railmotion-server

EXPOSE 8080
ENV PORT=8080

CMD ["/app/railmotion-server"]