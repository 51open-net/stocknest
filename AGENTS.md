# AGENTS.md

This file is the working guide for coding agents in the StockNest repository.
Read it before changing code.

## Project Summary

StockNest collects stock quotes and minute bars for mainland Chinese, Hong
Kong, and US markets. It stores shared data in MySQL, aggregates hourly and
daily bars, and serves external clients via authenticated Connect RPCs.
Watchlists are per user. Read-only queries must not trigger upstream pulls.

- Go 1.27.3
- Cobra for the command-line entry point
- TOML configuration with `.env` and `STOCKNEST_` environment overrides
- Standard-library `net/http` for routing and serving the optional frontend
- `log/slog` for structured JSON logs

## Repository Map

- `cmd/main.go`: Cobra commands, signal handling, logging, and server startup.
- `internal/config/`: TOML and environment loading, duration parsing, and
  validation.
- `internal/app/`: application assembly and lifecycle delegation.
- `internal/server/router.go`: health endpoint, optional static frontend, SPA
  fallback, security headers, request logging, and panic recovery.
- `internal/server/group.go`: listener creation, HTTP serving, and graceful
  shutdown.
- `configs/config.toml`: default local server configuration.
- `Makefile`: common build, test, run, and formatting commands.

Keep responsibilities in their existing packages. Put configuration rules in
`internal/config`, HTTP behavior in `internal/server`, and dependency wiring in
`internal/app` or `cmd`.

## Module Layout

Follow the same layout for business modules under `internal/module/<name>/`
as in `user` and `market`.

- Define the `Service` interface, shared errors, and service input and result
  types in the module root's `service.go`. Define DAO interfaces in `dao.go`.
  Keep the root package independent of the implementation subpackages. List
  request structs live in `model/` beside the model they select.
- Put persistence models in `model/` and database operations and migrations
  in `dao/`. DAO constructors return the module's DAO interfaces.
- Define a focused `<Model>DAO` interface for each persisted model. Put its
  private implementation and `New<Model>Dao` constructor in `dao/<model>.go`.
  Keep migration and initialization entry points in `dao/dao.go`.
- Embed `*db.BaseDAO[model.<Model>, model.<Filter>]` and define typed
  `db.F[T]` filters beside the models. Reuse common CRUD methods and
  `db.Option` helpers. Keep multi-table writes, upserts, and transactions in
  the owning DAO, and compose read-time joins with `db.WithJoin` in the
  service. Use `BaseDAO.Transaction` for atomic writes and pass the
  transaction connection to every participating DAO.
- Put business logic and external provider clients in `service/`. Define the
  implementation and `New(do.Injector) (<name>.Service, error)` in
  `service/service.go`. Resolve dependencies there and use DAO interfaces for
  persistence. Keep tests alongside the implementation they cover.
- Register service constructors with `do.Provide` in `internal/app`. Resolve
  the module's `Service` interface for routes and background jobs. Transport
  handlers accept this interface so tests can inject a mock.
- Keep `//go:generate mockgen` directives with the interfaces. After changing
  a contract, run `go generate ./internal/module/<name>` with `mockgen` on
  PATH. Include the generated `service_mock.go` and `dao_mock.go` in the
  module root and never edit them by hand.

## Data Access And Sorting

- Read through the `db.BaseDAO` CRUD methods instead of adding DAO methods that
  only forward arguments. `Find`, `FindOne`, `Count`, `Create`, `Update`, and
  `Delete` already cover most reads, and `db.Option` helpers compose the rest.
- Keep filters in `model/` as typed `db.F[T]` values. Build the query options in
  the service layer and pass them to the DAO call. Do not add pass-through
  methods such as `List` to a DAO interface only to forward an order string.
- Add a DAO method only when the operation needs the DAO's own connection:
  multi-table writes, upserts, transactions, or queries `BaseDAO` cannot
  express.
- Sort on the server. The request carries the order and the response rows are
  returned in that order, so the frontend must not re-sort the list.
- Return the models a service reads from the database as pointers, for example
  `[]*model.Quote`, `[]*model.MinuteKLine`, and `market.KLines.Hours` as
  `[]*model.HourKLine`. Copying struct values duplicates every row. The
  transaction scope in `market.KLineTx` follows the same rule. Keep value
  slices for payloads the service builds for a write, such as provider quotes
  and minute bars.

```go
func (s *Service) ListStocks(ctx context.Context, req market.ListStocksRequest) ([]*model.Stock, error) {
	return s.stocks.Find(ctx, nil,
		db.WithField("market_stocks.*, market_exchanges.name AS market, market_stocks.collection_enabled AS collection"),
		db.WithJoin("LEFT JOIN market_exchanges ON market_exchanges.id = market_stocks.exchange_id"),
		db.WithOrder(req.SortBy, model.StockSortFields),
	)
}
```

## List Requests

- List service methods take a `*model.<Name>Request` and return the rows plus
  the total count: `([]*model.<Model>, int, error)`.
- The request carries a `Count bool`. The service counts the matching rows only
  when it is true and returns 0 otherwise, so callers that render a whole list
  skip the extra query.
- Requests that page carry `Page` and `PageSize`. A `PageSize` of zero returns
  every matching row, and the transport layer applies the API defaults.
- A list that does not select a persisted model, such as the collection status
  list, keeps its rows in the module root and follows the same request shape.

## Sorting Contract

- List requests take a `sortBy` string: a comma-separated field list such as
  `collection,-market`. A leading `-` orders the field descending, and the
  fields apply in the order they are listed.
- Pass the client value straight to `db.WithOrder` and constrain it with
  `allowFields`. `db.WithOrder` drops unsupported fields, so a request never
  reaches SQL with an unknown column.
- List the sortable fields in `model/` beside the model, for example
  `model.StockSortFields`. Use a select alias when a client-facing name differs
  from a column, so requests can name the alias directly. Lists that are not
  backed by a persisted model keep their field list beside the type, for
  example `market.StatusSortFields`.
- Only the requested fields order the result. Rows that tie on every requested
  field keep the database order, so list the extra fields explicitly instead of
  relying on an implicit tie-breaker.
- When the service computes the sort value, such as a collection status,
  validate the expression in the service, order the rows there, and return
  `market.ErrSort` for unsupported or repeated fields.

## Development Commands

```bash
go mod tidy
make fmt
make test
make build
make run
```

The service starts at `http://127.0.0.1:8080` by default. Its health check is
`GET /healthz`. To use a frontend build, set `STOCKNEST_WEB_STATIC_DIR` to a
directory containing `index.html`.

Run focused tests while iterating, then run the full suite before finishing:

```bash
go test ./internal/config
go test ./internal/server
go test ./...
```

## Go Conventions

- Run `gofmt` on every changed Go file. `make fmt` formats `cmd` and `internal`.
- Prefer standard-library types and existing dependencies before adding a new
  package.
- Return contextual errors with `%w` and preserve errors for callers to inspect.
- Pass `context.Context` through long-running operations and honor cancellation.
- Keep exported APIs small and document new exported identifiers when needed.
- Use table-driven tests for related validation or HTTP cases.
- Use `t.TempDir()` for filesystem fixtures. Do not rely on the developer's
  working directory or machine-specific files.

## Configuration Contract

The default configuration file is `configs/config.toml`. Environment variables
use the `STOCKNEST_` prefix, followed by the nested field names, for example
`STOCKNEST_SERVER_PORT`, `STOCKNEST_SERVER_SHUTDOWN_TIMEOUT`, and
`STOCKNEST_WEB_STATIC_DIR`.

Configuration loading must continue to validate the host, port, positive
shutdown timeout, and supported log levels. Preserve the precedence in
`internal/config.Load`: TOML, `.env`, then the process environment.

## HTTP Behavior And Invariants

- Keep `GET /healthz` available even when no static frontend is configured.
- The static handler must require a regular `index.html` file when a web
  directory is configured.
- Preserve SPA fallback for application routes and return 404 for missing
  `assets/` files.
- Keep the security headers, request logging, and panic recovery middleware in
  the request path.
- Preserve graceful shutdown and its configured timeout. Treat an unexpected
  server stop as an error.
- Do not introduce handlers that expose local files outside the configured
  static directory.

## Change And Verification Guidelines

- Add or update tests with behavior changes, especially for config precedence,
  validation, routing, static-file fallback, and shutdown behavior.
- Keep user-facing documentation in `README.md` aligned with commands,
  configuration names, and service endpoints.
- Do not commit `.env`, local data, compiled binaries, coverage output, or
  frontend dependency/build directories.
- Avoid unrelated refactors and generated-file churn.

## Definition Of Done

A change is complete when it follows the package boundaries above, includes
focused regression coverage where behavior changed, is formatted, and passes
`go test ./...` and `go build ./...`.
