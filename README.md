# Loan Service

A service that manages the lifecycle of a loan for Amartha's Loan Engine (the
Loan Service problem from the code test). A loan moves through four states,
forward only:

```
proposed -> approved -> invested -> disbursed
```

It's written in Go with an in-memory store, so it runs with no external
dependency.

## Running

```bash
go test ./...        # tests
go run ./cmd/demo    # runs a loan through the whole lifecycle and prints each step
go run ./cmd/server  # starts the HTTP API on :8080
```

There's also a Makefile: `make test`, `make run`, `make server`, `make lint`
(lint needs [golangci-lint](https://golangci-lint.run)).

### Docker

```bash
docker compose up --build
```

Multi-stage build on a distroless base, so the image is small and runs as a
non-root user.

### Configuration

Settings come from environment variables (defaults in parentheses):

- `ADDR` (`:8080`)
- `AGREEMENT_BASE_URL` (`https://docs.amartha.local/agreements`): base URL for the generated agreement link
- `READ_HEADER_TIMEOUT`, `READ_TIMEOUT`, `WRITE_TIMEOUT`, `IDLE_TIMEOUT` (`5s` / `15s` / `15s` / `60s`)
- `SHUTDOWN_TIMEOUT` (`30s`)
- `MAX_BODY_BYTES` (`1048576`)

A bad value stops the server at startup with a clear error instead of running in
a broken state. Only `cmd/server` reads these; the demo uses fixed values.

Running with a custom environment:

```bash
# inline
ADDR=:9000 AGREEMENT_BASE_URL=https://docs.mycorp.com/agr go run ./cmd/server

# from a file
cp .env.example .env
set -a && source .env && set +a && go run ./cmd/server

# docker
docker run --rm -p 8080:8080 --env-file .env amartha/loan-service
```

(`set -a` exports the plain `KEY=VALUE` lines from `.env` so `go run` inherits
them, `set +a` turns it back off; Docker's `--env-file` doesn't need that.)

## API

Routes are under `/v1`, plus a `/healthz`. Uses the standard library router, no
framework.

```
POST   /v1/loans                      create a loan (proposed), returns 201 + Location
GET    /v1/loans/{id}                  the loan and its current state
POST   /v1/loans/{id}/approval        proposed -> approved
POST   /v1/loans/{id}/investments     add an investment (becomes invested once fully funded)
POST   /v1/loans/{id}/disbursement    invested -> disbursed
```

Example flow:

```bash
curl -i -X POST localhost:8080/v1/loans -H 'Content-Type: application/json' \
  -d '{"id":"L-1","borrower_id":"B-1","principal":5000000,"rate":"0.10","roi":"0.05"}'

curl -X POST localhost:8080/v1/loans/L-1/approval -H 'Content-Type: application/json' \
  -d '{"validator_employee_id":"EMP-1","proof_picture_url":"https://f/p.jpg","date":"2026-01-15T00:00:00Z"}'

curl -X POST localhost:8080/v1/loans/L-1/investments -H 'Content-Type: application/json' \
  -d '{"investor_id":"I-1","amount":5000000}'

curl -X POST localhost:8080/v1/loans/L-1/disbursement -H 'Content-Type: application/json' \
  -d '{"signed_agreement_url":"https://f/s.pdf","field_officer_employee_id":"OFF-1","date":"2026-01-20T00:00:00Z"}'
```

Status codes: `400` for bad input or malformed JSON, `404` if the loan doesn't
exist, `409` for a duplicate id or an out-of-order transition, `415` if the
`Content-Type` isn't `application/json`, `422` when an investment would exceed
the principal. Money is sent and returned as a JSON string (e.g. `"5000000"`) to
avoid float rounding on the client, and amounts are whole rupiah.

## Design

Clean-architecture layout, dependencies pointing inward:

```
internal/
  entity/              loan aggregate, state machine, value objects, errors
  usecase/             LoanService and its ports (repository, agreement, notifier)
  handler/             HTTP layer
  repository/inmemory/ in-memory repository
  agreement/           stub that returns the agreement link
  notifier/            logs the investor notification
  config/              env config
cmd/
  server/  demo/
```

```mermaid
stateDiagram-v2
    [*] --> proposed: create
    proposed --> approved: approve
    approved --> approved: addInvestment (sum < principal)
    approved --> invested: addInvestment (sum == principal)
    invested --> disbursed: disburse
    disbursed --> [*]
```

Some notes on the decisions:

- `Loan` is an aggregate root. The transitions (`Approve`, `AddInvestment`,
  `Disburse`) are methods on it and they enforce the rules: forward only,
  complete approval/disbursement data, and the total investment never exceeds
  the principal. When the investments add up to the principal the loan becomes
  `invested` automatically.

- Validation sits where it belongs: request format in the handler, the loan's
  own invariants in `NewLoan` and the transition methods, and the cross-cutting
  checks (duplicate id, id format) in the service. Since `NewLoan` validates on
  construction, an invalid loan can't be built.

- Side effects (generating the agreement letter, notifying investors) sit behind
  interfaces with stub implementations. They run when the loan becomes fully
  funded. The agreement is generated at that point because it reflects the final
  list of investors; the notification is best-effort (logged if it fails).

- Money uses `shopspring/decimal`, never `float64`.

- The repository hands out copies and serializes writes with a mutex, so two
  investments arriving at the same time can't push the total over the principal.
  With a real database this would be a transaction (`SELECT ... FOR UPDATE`).

## Assumptions

- The agreement letter is generated once the loan is fully funded, because it
  includes the investor list. This matches the brief ("once invested all
  investors receive ... link to agreement letter"). It's behind an interface, so
  generating it earlier would be a small change.
- Files (proof photo, signed agreement) are passed as URLs, not uploaded.
- Dates are provided by the caller (RFC 3339), as is the loan id.
- This service is only the lifecycle; it doesn't compute the repayment schedule
  (that's the billing problem). `rate` and `roi` are just stored.
- Email and PDF generation are stubbed.

## Out of scope / next steps

Things I deliberately left out to keep the assignment focused. With more time
these are the obvious next steps:

- **Derived totals.** `rate` and `roi` are stored as given. The brief says they
  "define" the total interest the borrower pays and the total profit investors
  receive, so a natural addition is to compute and expose `total_interest` and
  `total_roi` (e.g. `principal * rate` / `principal * roi`) on the loan response.
- **Auth / authz.** No authentication. In reality only certain roles may approve
  or disburse a loan, and those actions should be recorded in an audit trail.
- **Investors and staff are references, not managed here.** Investor, validator,
  and field-officer IDs are stored as-is. This service doesn't keep an investor
  registry, check an investor's available funds, or verify an employee against an
  HR/identity system; those belong to other services and would be validated or
  integrated there.
- **Real persistence.** The store is in-memory. A SQL repository (Postgres)
  would replace it, and the per-request locking becomes a DB transaction
  (`SELECT ... FOR UPDATE` or an optimistic version column).
- **Real side effects.** The agreement service and notifier are stubs. Production
  would render a PDF to object storage and send email; the notification would use
  an outbox with retries instead of the current best-effort log.
- **File uploads.** The proof photo and signed agreement are passed as URLs;
  a real version would accept uploads and store them.
- **Idempotency keys** on the mutating endpoints, so a retried request can't
  double-apply.
- **Observability.** Structured logging is there; tracing and metrics would come
  next.
- **Server-generated IDs.** The loan id is client-provided for simplicity; a
  production API would likely generate it (e.g. ULID).
- **Rate limiting** on the public endpoints.

## Tests

`go test ./...` covers the aggregate (transitions and invariants), the service
(including the full funding flow with fake adapters), the HTTP handlers, and
config. One test fires many investments at the same loan concurrently to check
the total never exceeds the principal; run the suite with `-race` to exercise it.
