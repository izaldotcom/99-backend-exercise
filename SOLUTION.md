# Backend Tech Challenge — Go (Echo) Solution

This submission implements the **User Service** and **Public API Layer** in **Go** using the **Echo** framework, while integrating with the existing **Listing Service** (`listing_service.py`) exclusively over HTTP REST APIs.

## Architecture

```text
                       ┌─────────────────────────────┐
  External Clients ───►│   Public API (Go / Echo)    │  :8080
  (JSON over HTTP)     │   - No direct DB access     │
                       │   - Orchestration & BFF     │
                       └──────┬───────────────┬──────┘
                              │ REST (form/   │ REST (form/
                              │ query params) │ query params)
                              ▼               ▼
             ┌─────────────────────┐   ┌─────────────────────────┐
             │  Listing Service    │   │  User Service           │
             │  (Python / Tornado) │   │  (Go / Echo)            │
             │  :6000              │   │  :6001                  │
             └──────────┬──────────┘   └────────────┬────────────┘
                        │                           │
                        ▼                           ▼
                 [ listings.db ]              [ users.db ]
```

### Microservice Design Highlights

- **Independent Go Modules**: `user-service/` and `public-api/` each maintain their own `go.mod`, binary entrypoint, and `Dockerfile` with zero shared internal packages.
- **Database-per-Service Isolation**: `user-service` exclusively owns `users.db` (pure-Go SQLite via `modernc.org/sqlite`, WAL mode enabled, zero CGO required), `listing_service.py` exclusively owns `listings.db`, and `public-api` has no database access at all.
- **Clean Layered Architecture**: Separated into `handler` (HTTP/Echo) -> `service` (business logic & validation) -> `repository`/`client` (SQLite / downstream HTTP) with interfaces for full unit testability.
- **N+1 Mitigation & Concurrency**: On `GET /public-api/listings`, `public-api` deduplicates `user_id` values across the page and fetches unique users concurrently with bounded parallelism and context cancellation.
- **Graceful Degradation & Referential Integrity**:
  - `POST /public-api/listings` validates input and verifies the referenced `user_id` exists in `user-service` before calling `listing-service`.
  - `GET /public-api/listings` degrades gracefully (`"user": null`) if an orphaned listing references a missing user, while surfacing genuine upstream failures as `502 Bad Gateway` / `504 Gateway Timeout`.
- **Production Readiness**: Configured HTTP server/client timeouts, structured logging via `log/slog`, panic recovery, request IDs, and graceful shutdown on `SIGINT`/`SIGTERM`.

---

## Project Structure

```text
.
├── listing_service.py          # Existing Listing Service (Python Tornado, untouched)
├── python-libs.txt             # Existing Python dependencies
├── Dockerfile.listing          # Container for Listing Service (Python 3.9)
├── docker-compose.yml          # One-command startup for all 3 services
├── user-service/               # Independent Go Echo microservice (:6001)
│   ├── go.mod
│   ├── Dockerfile
│   ├── cmd/server/main.go
│   └── internal/
│       ├── config/
│       ├── docs/               # Embedded OpenAPI 3.0 spec & Swagger UI
│       ├── model/
│       ├── repository/         # Pure-Go SQLite (modernc.org/sqlite) + tests
│       ├── service/            # Validation & business logic + tests
│       └── handler/            # Echo HTTP handlers + tests
└── public-api/                 # Independent Go Echo Public API (:8080)
    ├── go.mod
    ├── Dockerfile
    ├── cmd/server/main.go
    └── internal/
        ├── config/
        ├── docs/               # Embedded OpenAPI 3.0 spec & Swagger UI
        ├── model/
        ├── client/             # Downstream REST clients (Listing & User) + tests
        ├── service/            # Orchestration, dedup & concurrent fetch + tests
        └── handler/            # Echo HTTP handlers + tests
```

---

## Running the Services

### Option 1: Run Locally (3 Terminals)

1. **Listing Service** (`:6000`) — follow the Python setup in `README.md`:

   ```bash
   python listing_service.py --port=6000 --debug=true
   ```

2. **User Service** (`:6001`):

   ```bash
   cd user-service
   go run ./cmd/server --port=6001 --db=users.db --debug=true
   ```

3. **Public API** (`:8080`):
   ```bash
   cd public-api
   go run ./cmd/server \
     --port=8080 \
     --listing-service-url=http://localhost:6000 \
     --user-service-url=http://localhost:6001 \
     --debug=true
   ```

All options can also be configured via environment variables (`PORT`, `DB_PATH`, `LISTING_SERVICE_URL`, `USER_SERVICE_URL`, `HTTP_TIMEOUT`, `DEBUG`).

### Option 2: Run with Docker Compose

```bash
docker compose up --build
```

Services will be exposed on:

- Listing Service: `http://localhost:6000` (override with `LISTING_PORT`)
- User Service: `http://localhost:6001` (override with `USER_PORT`) — Swagger UI at `http://localhost:6001/swagger`
- Public API: `http://localhost:8081` (defaults to `8081` to avoid common port `8080` conflicts; override with `PUBLIC_API_PORT=8080 docker compose up --build`) — Swagger UI at `http://localhost:8081/swagger`

`public-api` waits for both `listing-service` (`/listings/ping`) and `user-service` (`/users/ping`) Docker healthchecks before starting.

> Note: `listing-service` (`:6000`) and `user-service` (`:6001`) ports are published in `docker-compose.yml` for convenient local verification. In production, only `public-api` should be publicly exposed.

### Swagger / OpenAPI UI

Both Go services embed an OpenAPI 3.0 specification and serve an interactive Swagger UI:

- **Public API Swagger UI**: `http://localhost:8081/swagger` (raw spec: `/swagger/openapi.yaml`)
- **User Service Swagger UI**: `http://localhost:6001/swagger` (raw spec: `/swagger/openapi.yaml`)

---

## Running Tests

```bash
# User Service tests (repository, service, handler)
cd user-service
go test -v ./...

# Public API tests (HTTP clients, orchestration service, handler)
cd ../public-api
go test -v ./...
```

---

## Example API Calls

_(Uses `http://localhost:8081` for the Docker Compose default; replace with `8080` if running locally via `go run` or with `PUBLIC_API_PORT=8080`.)_

### 1. Create User (Public API)

```bash
curl -s -X POST http://localhost:8081/public-api/users \
  -H "Content-Type: application/json" \
  -d '{"name": "Suresh Subramaniam"}'
```

### 2. Create Listing (Public API)

```bash
curl -s -X POST http://localhost:8081/public-api/listings \
  -H "Content-Type: application/json" \
  -d '{"user_id": 1, "listing_type": "rent", "price": 6000}'
```

### 3. Get Listings with Hydrated Users (Public API)

```bash
curl -s "http://localhost:8081/public-api/listings?page_num=1&page_size=10"
curl -s "http://localhost:8081/public-api/listings?user_id=1"
```

### 4. Direct User Service Endpoints (Internal)

```bash
# Create user (form-urlencoded)
curl -s -X POST http://localhost:6001/users \
  -d "name=Lorel Ipsum"

# Get all users
curl -s "http://localhost:6001/users?page_num=1&page_size=10"

# Get specific user
curl -s "http://localhost:6001/users/1"
```
