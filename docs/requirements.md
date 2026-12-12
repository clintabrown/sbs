# Requirements and Design Decisions

This document records the decisions from the design interviews. It is the shared understanding before implementation. Each decision has the question number from the interview.

Status: living document.

## 1. Scope and claim

- The context is a banking service. A **Company** (the banking service) holds money in **Accounts** for its sellers. The Company gives **Book transfers** between those accounts. (Q1)
- The service is a payments provider that holds money for businesses. It does not move money outside its own accounts.
- The currency is Australian dollars (AUD). (Q9)
- The service **aligns with** named standards. It does not claim to conform to bank or licensing regulation. A small service cannot show conformance. (Q13)
- All data is stored and processed in Australia. This is an analogy to health record residency rules, not compliance with them.

## 2. Inputs

Two CSV files, supplied for one Company. See `docs/notes.md` for the sample data.

- **Opening balances file**: account number, balance. Two columns.
- **Transfer file**: from account, to account, amount. Three columns.
- Both files have no header row. (Q10)
- Every transfer upload has a value date. (Q17)
- Amounts are decimal AUD with at most two decimal places in the file. The service stores whole cents.

## 3. Domain model

- **Company**: the banking service that owns accounts and sends files.
- **Account**: one store of money, identified by a 16-digit account number. The number is text, not a number.
- **Book transfer**: an instruction to move money from one account to another inside the service.
- **Transfer file**: one file of book transfers.
- **Opening balance**: the first amount in an account. The service records it as a credit ledger entry with transaction type `opening_balance`.
- **Ledger entry**: one debit or credit on an account. Each entry has a transaction type: `book_transfer` or `opening_balance`. A book transfer makes two ledger entries.
- **Account holder**: the seller. It is a glossary term only. The data model does not include it now. (Q12)
- The word "customer" means only the provider's own clients. The word "transaction" means only a database transaction.

## 4. Account and file invariants

- The sending account must belong to the Company that sends the file. The receiving account only has to exist. (Q5)
- Opening balances load one time. A second upload for an existing account is rejected. The whole file applies, or none of it applies. (Q6)
- A file is applied in file order, from top to bottom. Each outcome has a row number. (Q14)
- A Company can hold many accounts. The service supports many Companies from day one. One Company, "Alpha Sales", is created at startup. (Q21)

## 5. File-level rejection

The service rejects the whole file, and applies nothing, if any of these conditions is true. (Q16)

- The file is empty.
- A row does not have the correct number of fields. The final line ending is permitted. A blank row is not.
- The content is not decodable text.
- The file has more rows than the configured limit.

The same rules apply to opening balance files, with two fields per row. For opening balances, any invalid row also rejects the whole file.

A transfer file can arrive twice. The client must send an `Idempotency-Key` header. (Q40)

- The same key with the same request replays the first result.
- The same key with a different request returns `409 Conflict`.

## 6. Row-level rejection

A well-formed row is rejected on its own, with a reason, if any of these conditions is true. The other rows still apply. (Q15, Q39)

- The account number is not exactly 16 digits.
- The amount is not a number with at most two decimal places.
- The amount is zero or negative.
- The amount is below the configured minimum, or above the configured maximum.
- The sending account and the receiving account are the same.
- The sending account is unknown, or it does not belong to the Company. This is one reason for both cases, to prevent probing.
- The receiving account is unknown.
- The sending account or the receiving account is not active.
- The sending account balance would go below zero.

The reasons above follow Stripe Connect error codes, such as `balance_insufficient`, `account_invalid`, `amount_too_small` and `amount_too_large`. Stripe documents that pending funds do not count as an available balance.

Accounts have a status: `active` or `closed`. A loaded account starts as `active`. Version 1 has no endpoint to change the status.

Two identical rows in one file are two separate transfers. Both are valid.

## 7. Processing

- An upload is staged first. The API returns `202 Accepted` with a file ID. (Q41)
- A background worker applies the rows in file order, in chunks of 10,000 rows. The chunk size is a constant, not a setting.
- The worker runs in a separate process from the API. (Q42)
- The worker claims the next file with `FOR UPDATE SKIP LOCKED`. It processes one file at a time, in upload order. (Q43)
- Each chunk is one database transaction. The checkpoint is written in the same transaction. A crash resumes from the checkpoint.
- Account rows are not locked in a fixed order. The worker processes one file at a time, so two transfer files cannot deadlock each other.
- A transfer and the balance update are one database transaction. (Q8)
- A database rule prevents a negative balance.
- The default limits are 1,000,000 rows and 100 MiB. Both are configurable. (Q18, Q41)
- After each file, the service recalculates each changed balance from its ledger entries. It logs an error if the result differs. (Q20)

## 8. Money and records

- Amounts are whole cents in a signed 64-bit integer. Never floating point. (Q9)
- Each account has a stored balance and a ledger. Every change writes a ledger entry and updates the balance in one transaction. (Q8)
- A ledger entry has a transaction type. A `book_transfer` entry belongs to a book transfer. An `opening_balance` entry is a credit, has no book transfer and can have a zero amount. The database enforces these rules with a check constraint.
- Ledger entries and book transfers are never updated or deleted. The service database role cannot update or delete them.
- Records are kept for seven years. (Q19)

## 9. API and authentication

- The interface is an HTTP REST API. (Q7)
- The API is designed OpenAPI-first. `api/openapi.yaml` is OpenAPI 3.1. The service serves it at `/openapi.yaml`. (Q34)
- Swagger UI runs in Docker Compose at `http://localhost:8081`. Its container proxies the API, so it reads the document from the `/openapi.yaml` endpoint on the same origin.
- A client needs only port 8081 for Swagger UI. This includes GitHub Codespaces.
- The API allows cross-origin requests. Swagger UI can read the document and send test requests.
- Tests check real responses against the document. The service does not validate requests against it at runtime. (Q35)
- Authentication uses bearer tokens. Each token has a readable prefix, an optional expiry and a revocation state. A Company can have more than one token. Tokens are stored as hashes only. (Q22)
- The Company comes from the token. It never comes from the request content.
- Failed authentication returns the same `401` response for every cause. The service never logs the token.

The API is versioned in the path as `/v0`. (Q44)

Endpoints:

- `POST /v0/opening-balances`: load opening balances.
- `POST /v0/transfer-files`: upload a transfer file.
- `GET /v0/transfer-files/{id}`: file status and summary.
- `GET /v0/transfer-files/{id}/results`: row results, paginated.
- `GET /v0/accounts`: list the Company's accounts, paginated.
- `GET /v0/accounts/{accountNumber}`: one account and its balance.
- `GET /health`, `GET /ready`, `GET /openapi.yaml`: operations.

The upload sends the CSV as the request body. The content type is `text/csv`. The query parameter `value_date` gives the date. The header `Idempotency-Key` is mandatory. (Q45)

A malformed file returns `422`. No file record is kept. A valid file returns `202` with a file ID and a `Location` header. The file states are `queued`, `processing`, `completed` and `failed`. (Q47)

An opening balance load is complete or absent. Success returns `200`. An existing account returns `409`. An invalid row returns `422`. (Q48)

Money in JSON is `amount_cents`, an integer, with `currency` set to `AUD`. (Q49)

Each row result has a row number, a status, a reason code, a transfer ID and the row as received. The reason codes are:

- `ACCOUNT_NUMBER_INVALID`
- `AMOUNT_INVALID`
- `AMOUNT_TOO_SMALL`
- `AMOUNT_TOO_LARGE`
- `SAME_ACCOUNT`
- `SOURCE_ACCOUNT_UNAVAILABLE`
- `SOURCE_ACCOUNT_INACTIVE`
- `DESTINATION_ACCOUNT_UNAVAILABLE`
- `INSUFFICIENT_FUNDS`

Errors use RFC 9457 Problem Details. (Q51)

All dates and times use RFC 3339. (Q52)

Lists use a cursor. The parameters are `limit` (default 100, maximum 1000) and `cursor`. (Q53)

A client polls the file endpoint. A pending file returns `Retry-After: 5`. (Q54)

`/health` checks the process. `/ready` checks the database and the migrations. (Q57)

A request for another Company's file returns `404`. (Q59)

Rate limiting uses a token bucket in the process. The limits are per Company and configurable. Defaults: 60 requests per minute, burst 20, and 6 uploads per minute. A gateway can enforce the limits in a multi-instance deployment. (Q58)

## 10. Operations and security

- The service starts and stops gracefully. It has health endpoints.
- The API serves HTTPS when a certificate is configured. Local certificates come from `mkcert`. HTTPS responses carry the HSTS header. (Q61)
- Logging uses `log/slog` and writes JSON logs. (Q23)
- Docker Compose runs the API, the worker, Postgres, Flyway and Swagger UI.
- The service uses `jmoiron/sqlx`. (Q24)
- Flyway runs in its own one-off container before the service starts.
- The database has two roles: a service role for the API and the worker, and an admin role for the token command. Flyway runs as the database owner and changes the schema. The service role cannot change the schema.

## 11. Tooling and quality

- Go standard library HTTP router. (Q25)
- Configuration from environment variables, validated at startup.
- Standard library structured logger (`log/slog`).
- `golangci-lint` with `gofumpt`. Cyclomatic complexity limit: 10. (Q26)
- `govulncheck` for known vulnerabilities.
- `hadolint` for the Dockerfile.
- Test coverage of at least 90% for hand-written code. Generated code is excluded.
- The Makefile runs all checks.

## 12. Testing

- Tests are orthogonal. Each test checks one behaviour and does not depend on another test. (Q27)
- All Go tests use a table-driven structure. A slice of named cases runs with `t.Run`.
- Test names state the object and the behaviour, for example `TestAccount_Debit_rejects_amount_below_zero`.
- Unit tests are Go tests. Integration tests are Go tests against a real Postgres in Docker. (Q36)
- End-to-end tests are not a requirement.

## 13. Documentation

- `README.md` is the entry point.
- Diagrams use Mermaid. The documentation has at most three diagrams. (Q33)
- Prose in the README, `/docs` and the glossary uses ASD-STE100 Simplified Technical English. Code, comments, log messages and API error messages do not. (Q31)
- The STE rules are defined in `AGENTS.md`. No script enforces them. (Q32)

## 14. Deferred

These items are out of scope for version 1. They are recorded in the explanation documents.

- Account holder records and identity data. (Q12)
- More than one currency. (Q9)
- Pending and available balances.
- Per-account velocity limits.
- Fraud and risk blocks.
- Account status changes.
- Parallel file processing.
- End-to-end tests.
