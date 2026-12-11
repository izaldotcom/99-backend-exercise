FROM golang:1.25-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/public-api ./cmd/server

FROM alpine:3.21

WORKDIR /app
RUN adduser -D -u 10001 appuser
COPY --from=builder /out/public-api /app/public-api

USER appuser
ENV PORT=8080
ENV LISTING_SERVICE_URL=http://listing-service:6000
ENV USER_SERVICE_URL=http://user-service:6001
ENV HTTP_TIMEOUT=5s
ENV DEBUG=false

EXPOSE 8080
ENTRYPOINT ["/app/public-api"]
