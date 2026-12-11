FROM golang:1.25-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/user-service ./cmd/server

FROM alpine:3.21

WORKDIR /app
RUN adduser -D -u 10001 appuser && mkdir -p /data && chown -R appuser:appuser /data /app
COPY --from=builder /out/user-service /app/user-service

USER appuser
ENV PORT=6001
ENV DB_PATH=/data/users.db
ENV DEBUG=false

EXPOSE 6001
ENTRYPOINT ["/app/user-service"]
