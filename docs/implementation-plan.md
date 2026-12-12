# Implementation Plan

This plan builds the service in `docs/requirements.md`. It gives the shape of the system, the repository layout, the order of work and the checks for each step.

## 1. Shape of the system

- One Go module: `github.com/clintabrown/sbs`.
- One binary, `sbs`, with three commands:
  - `sbs api`: the HTTP API.
  - `sbs worker`: the file processor.
  - `sbs token create`: the token administrator.
- The API and the worker are separate processes. They share one Docker image and one compose file.
- The code has three layers:
  - `domain`: the rules for money, accounts, book transfers and ledger entries. It has no external dependencies.
  - `app`: the use cases. It defines ports as Go interfaces.
  - `adapters`: HTTP and Postgres. They implement the ports.

```mermaid
flowchart LR
  company[Company] -->|"CSV and bearer token"| api["sbs api"]
  api -->|"stage rows"| db[(PostgreSQL)]
  worker["sbs worker"] -->|"apply rows in file order"| db
```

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

The transfer file states:

```mermaid
stateDiagram-v2
  [*] --> queued
  queued --> processing: worker claims file
  processing --> completed: all rows applied
  processing --> failed: file cannot finish
  completed --> [*]
  failed --> [*]
```

## 2. Repository layout

```
.
├── AGENTS.md                 # working rules, including the STE rules
├── Makefile                  # every check is one target
├── compose.yaml              # api, worker, postgres, flyway, roles, swagger-ui
├── Dockerfile                # one image, three commands
├── api/
│   ├── openapi.yaml          # the API contract, written first
│   └── swagger-ui/           # Swagger UI image and same-origin proxy
├── cmd/
│   └── sbs/
│       ├── main.go           # subcommand dispatch
│       ├── api.go
│       ├── worker.go
│       └── token.go
├── internal/
│   ├── config/               # environment configuration, validated
│   ├── domain/               # pure model and rules
│   ├── app/                  # use cases and ports
│   ├── adapter/
│   │   ├── http/             # handlers, middleware, problem details
│   │   └── postgres/         # repositories with sqlx
│   └── observability/        # slog logging
├── db/
│   ├── migration/            # Flyway versioned migrations
│   └── dev/                  # local-only seed data and role bootstrap
├── docs/                     # explanation documents and this plan
├── test/                     # integration test helpers
└── tools/                    # coverage filter
```

## 3. Milestones

Each milestone ends with a green `make lint test` and a working stack.

### M0 - Skeleton runs

- Create the module, the Makefile and the `golangci-lint` configuration.
- Add the configuration package with validation at startup.
- Add the HTTP server with `/health`, `/ready` and graceful shutdown on `SIGTERM`.
- Add the Dockerfile, `compose.yaml`, and the Flyway container.
- Add optional TLS with `mkcert` certificates.
- Add the first migration.

Done when: `make up` starts the stack, `/health` and `/ready` answer, and a `SIGTERM` stops the process cleanly.

### M1 - Domain model

- Add `Money` (cents), `AccountNumber` (16 digits), `Account`, `LedgerEntry` and `BookTransfer`.
- Add the rules: an amount is positive, the accounts differ, and a debit cannot make the balance negative.
- Write unit tests for each rule. Name them `TestType_Method_condition`.

Done when: unit tests pass, and every function has a cyclomatic complexity below 10.

### M2 - Persistence

- Write the migrations for `companies`, `accounts`, `book_transfers`, `ledger_entries`, `api_tokens`, `transfer_files`, `transfer_items` and `idempotency_keys`.
- Add the database constraints: account number format, unique account per Company, non-negative balance, and foreign keys.
- Add the `ledger_entries.transaction_type` column with a check. A `book_transfer` entry has a Book transfer and a positive amount. An `opening_balance` entry is a credit, has no Book transfer and is not negative.
- Add a deferred trigger. It rejects a Book transfer that does not have one matching debit and credit.
- Add the service role. Flyway runs as the database owner. The API and worker connect as the service role. A one-off `roles` service sets the local service password. The service role cannot update or delete `book_transfers` or `ledger_entries`.
- Write the repositories with `sqlx`.
- Write integration tests against a real Postgres.

Done when: the database rejects a negative balance and a delete of a ledger entry, even when the test uses the service role.

### M3 - Opening balances

- Write the streaming CSV parser for two columns.
- Load the file in one transaction.
- Store each Opening balance as an Account and a credit Ledger entry with transaction type `opening_balance`.
- Add `POST /v0/opening-balances`.

Done when: a valid file loads, a second load returns `409`, and one bad row returns `422` with the row number.

### M4 - Upload and staging

- Write `api/openapi.yaml` for the upload endpoint.
- Add `POST /v0/transfer-files` with `text/csv`, `value_date` and `Idempotency-Key`.
- Stream the rows into `transfer_items` with row numbers.
- Apply the file-level checks.
- Return `202` with a `Location` header.
- Store the idempotency result. A replay returns the first response with `Idempotent-Replayed: true`. A key with different content returns `409`.

Done when: a malformed file returns `422` and leaves no file record, and a replay applies nothing.

### M5 - Worker

- Claim one file at a time with `FOR UPDATE SKIP LOCKED`, in upload order.
- Process rows in chunks of 10,000, in file order, in separate transactions.
- Do not lock account rows in a fixed order. Only one file is processed at a time.
- Apply the row rules and record the reason codes.
- Write the checkpoint in the same transaction as the chunk.
- Reconcile each changed balance from the ledger after the file.

Done when: a killed worker resumes at the checkpoint, a rejected row does not stop the file, and the same input gives the same output twice.

### M6 - Read endpoints

- Add the file status and summary.
- Add the paginated results.
- Add the accounts list and one account.

Done when: pages are stable while new rows are written, and another Company receives `404`.

### M7 - Security

- Add token hashing, prefix, expiry and revocation.
- Add the authentication middleware.
- Add the in-process rate limiter.
- Add `sbs token create`.

Done when: a missing or bad token returns `401`, and the limiter returns `429` with `Retry-After`.

### M8 - Logging

- Add `slog` JSON logs to the API and the worker.

Done when: the API and the worker write JSON logs.

### M9 - Documentation and quality gate

- Write the README.
- Create at most three Mermaid diagrams.
- Add Swagger UI to `compose.yaml` at `http://localhost:8081`. Its container proxies `/openapi.yaml` and the API paths, so the browser uses one origin.
- Add the cross-origin headers. Swagger UI can read the document and send test requests.

Done when: `make verify` passes from a clean checkout, and `make up` serves Swagger UI with the document loaded.

## 4. Testing

- Unit tests sit beside the code.
- Integration tests use the build tag `integration` and need a real Postgres.
- One command runs both: `go test -tags=integration -coverprofile=coverage.out ./...`.
- Generated code is excluded. `tools/coverage-filter` removes files with a "Code generated" header from the profile. A test checks the filter.
- Tests are independent. Each integration test uses its own Company and account numbers. No test depends on another.
- The OpenAPI response check uses a Go validator in the integration tests.

## 5. Confirmed choices

1. The integration tests use the Postgres service in Docker Compose.
2. The token command uses a separate `admin` role.
3. `make token` creates the development token. No token hash is stored in the repository.
