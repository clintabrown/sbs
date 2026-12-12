# sbs

A payments ledger for a banking service. A **Company** holds money in **Accounts** and sends daily **Transfer files** of **Book transfers**. The service applies each Book transfer and records every change as a **Ledger entry**.

- Money is Australian dollars (AUD), stored as integer cents. The service never uses floating point.
- An Account number has 16 digits. The service stores it as text.
- The database rejects a Book transfer that makes an Account balance negative.
- Book transfers and Ledger entries are append-only. The service role cannot update or delete them.

## Architecture

```mermaid
flowchart LR
  company[Company] -->|"CSV and bearer token"| api["sbs api"]
  api -->|"stages rows"| db[(PostgreSQL)]
  worker["sbs worker"] -->|"applies rows in file order"| db
```

The service has three layers:

- `domain`: the rules for money, Accounts, Book transfers and Ledger entries. It has no external dependencies.
- `app`: the use cases. It defines ports as Go interfaces.
- `adapters`: HTTP and Postgres. They implement the ports.

The API and the worker are separate processes. They share one Docker image and one compose file.

1. The API stages the rows of a Transfer file.
2. The worker claims one file at a time, in upload order.
3. The worker applies the rows in file order, in chunks of 10,000 rows.
4. Each chunk is one database transaction. The checkpoint is in the same transaction.

The data model:

```mermaid
erDiagram
  COMPANY ||--o{ ACCOUNT : owns
  COMPANY ||--o{ API_TOKEN : holds
  COMPANY ||--o{ TRANSFER_FILE : sends
  ACCOUNT ||--o{ LEDGER_ENTRY : records
  BOOK_TRANSFER ||--|{ LEDGER_ENTRY : posts
  TRANSFER_FILE ||--o{ TRANSFER_ITEM : stages
  TRANSFER_ITEM ||--o| BOOK_TRANSFER : applies
```

A Transfer file has four states:

```mermaid
stateDiagram-v2
  [*] --> queued
  queued --> processing: worker claims file
  processing --> completed: all rows applied
  processing --> failed: file cannot finish
  completed --> [*]
  failed --> [*]
```

## Quick start

Requirements:

- Go 1.27
- Docker with Compose
- `mkcert` for local TLS certificates

Start the stack:

```sh
make up
curl https://localhost/health
curl https://localhost/ready
```

Open <http://localhost:8081> for Swagger UI. Its container proxies the API, so the contract loads from the same origin.

In GitHub Codespaces, forward port 8081 and open the forwarded URL. You do not need to forward the API port.

The stack runs the API, the worker, Postgres, Flyway and Swagger UI. It also runs a one-off role setup. The API listens on HTTPS port 443 on the host.

Create a development API token:

```sh
make token
```

The command prints the token one time. Store the token in a shell variable:

```sh
export TOKEN="<token>"
```

Stop the stack:

```sh
make down
```

If you do not want TLS, read [Run the service with TLS](docs/how-to/run-with-tls.md).

## Use the API

Load Opening balances from a CSV file with two columns: account number and balance.

```sh
curl -X POST https://localhost/v0/opening-balances \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: text/csv" \
  --data-binary @data/account_balances.csv
```

Upload a Transfer file from a CSV file with three columns: from account, to account and amount. The upload must have a `Value date` and an `Idempotency-Key`.

```sh
curl -X POST "https://localhost/v0/transfer-files?value_date=2026-12-12" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: text/csv" \
  -H "Idempotency-Key: 6f1c2d9e-upload-1" \
  --data-binary @data/transactions.csv
```

A valid upload returns `202 Accepted` with a `Location` header. A replay of the same key returns the first response with `Idempotent-Replayed: true`. The same key with different content returns `409 Conflict`.

Read the file and its results:

```sh
curl https://localhost/v0/transfer-files/$FILE_ID -H "Authorization: Bearer $TOKEN"
curl "https://localhost/v0/transfer-files/$FILE_ID/results?limit=100" -H "Authorization: Bearer $TOKEN"
```

Read the Accounts:

```sh
curl "https://localhost/v0/accounts?limit=100" -H "Authorization: Bearer $TOKEN"
curl https://localhost/v0/accounts/$ACCOUNT_NUMBER -H "Authorization: Bearer $TOKEN"
```

### Endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/v0/opening-balances` | Load Opening balances |
| `POST` | `/v0/transfer-files` | Upload a Transfer file |
| `GET` | `/v0/transfer-files/{id}` | File status and summary |
| `GET` | `/v0/transfer-files/{id}/results` | Row results, paginated |
| `GET` | `/v0/accounts` | List the Accounts of the Company |
| `GET` | `/v0/accounts/{accountNumber}` | One Account and its balance |
| `GET` | `/health` | Process health |
| `GET` | `/ready` | Database and migration readiness |
| `GET` | `/openapi.yaml` | The OpenAPI contract |

The OpenAPI contract is in [api/openapi.yaml](api/openapi.yaml). Errors use RFC 9457 Problem Details.

## Configuration

The service reads configuration from environment variables. It validates the values at startup.

| Variable | Default | Use |
| --- | --- | --- |
| `DATABASE_URL` | required | Postgres connection for the API and the worker |
| `DATABASE_ADMIN_URL` | required for `token` | Postgres connection for the admin role |
| `HTTP_ADDR` | `:8080` | API listen address |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `SHUTDOWN_TIMEOUT` | `10s` | Graceful shutdown timeout |
| `MAX_UPLOAD_BYTES` | `104857600` | Maximum upload size (100 MiB) |
| `MAX_FILE_ROWS` | `1000000` | Maximum rows in one file |
| `CHUNK_SIZE` | `10000` | Rows in one worker transaction |
| `MIN_TRANSFER_CENTS` | `1` | Smallest Book transfer |
| `MAX_TRANSFER_CENTS` | `10000000000` | Largest Book transfer |
| `RATE_LIMIT_PER_MINUTE` | `60` | Requests per minute for each Company |
| `RATE_LIMIT_BURST` | `20` | Request burst for each Company |
| `UPLOADS_PER_MINUTE` | `6` | Uploads per minute for each Company |
| `TLS_CERT_FILE` | empty | TLS certificate. Set it with `TLS_KEY_FILE` |
| `TLS_KEY_FILE` | empty | TLS private key. Set it with `TLS_CERT_FILE` |

## Development

Run every local check:

```sh
make verify
```

The targets are:

| Target | Action |
| --- | --- |
| `make build` | Compile all packages |
| `make test` | Run the unit tests |
| `make test-integration` | Run the integration tests against Postgres |
| `make coverage` | Run all tests and enforce the 90% coverage gate |
| `make lint` | Run `golangci-lint` |
| `make fmt` | Format the code |
| `make vet` | Run `go vet` |
| `make verify` | Run format, lint, vet and unit tests |

Integration tests use the build tag `integration` and need a real Postgres. The `make test-integration` target starts Postgres, runs Flyway and sets the role passwords first.

Generated code is excluded from coverage. `tools/coverage-filter` removes files with a "Code generated" header from the profile.

## Inspect the database

Start the stack first. Then open a `psql` shell in the Postgres container:

```sh
docker compose exec postgres psql -U sbs -d sbs
```

The `make up` target runs the Flyway migrations before the API starts. The database owner is `sbs`. The service role is `sbs_service` and the admin role is `sbs_admin`. The local passwords are in `compose.yaml`.

From the host, connect with:

```sh
psql "postgres://sbs:sbs@localhost:5432/sbs?sslmode=disable"
```

Data persists in the `postgres-data` volume. To remove the data, run `docker compose down -v`.

## Project layout

```
api/                 OpenAPI contract
cmd/sbs/             One binary: api, worker, token and healthcheck
internal/config/     Environment configuration
internal/domain/     Pure model and rules
internal/app/        Use cases and ports
internal/adapter/    HTTP and Postgres adapters
internal/auth/       Token generation and hashing
internal/csvfile/    Streaming CSV parser
internal/observability/  Structured logging
internal/ratelimit/  In-process rate limiter
db/migration/        Flyway migrations
db/dev/              Local role setup
docs/                Requirements, plan and how-to guides
tools/coverage-filter/  Coverage filter and gate
```

## Documentation

- [Requirements and design decisions](docs/requirements.md)
- [Implementation plan](docs/implementation-plan.md)
- [Run the service with TLS](docs/how-to/run-with-tls.md)
- [Glossary](GLOSSARY.md)
- [Coding challenge](docs/notes.md)
