# golang-sqlx

Fiber + `jmoiron/sqlx` + Postgres reference: the sqlx (no-ORM) counterpart
to `golang-postgresql`, same entity and endpoints, hand-written SQL
instead of GORM's query builder.

## Run

```bash
docker compose up -d --build
curl -X POST http://localhost:8080/audit-log \
  -H "Content-Type: application/json" \
  -d '{"actor_id":42,"action":"login","entity_type":"session"}'
curl "http://localhost:8080/audit-log?actor_id=42"
```

The app runs pending migrations on startup, then serves on `:8080`. See
`curl/flow.md` for a full walkthrough.

## Endpoints

- `POST /audit-log`
- `GET /audit-log?actor_id=X` (`page`, `limit` optional)

See `curl/flow.md` for full request/response examples.

## Schema (`migrations/`)

1. **`0001_create_audit_log_table`** - `audit_log` (`actor_id`, `action`,
   `entity_type`, `entity_id`, `metadata jsonb`, `created_at`). Unlike the
   GORM-based siblings, sqlx has no auto-timestamp convention, so the
   SQL-level `DEFAULT now()` is the real and only source of `created_at`.
2. **`0002_add_actor_id_index`** - composite index on `(actor_id,
   created_at DESC)`, covering the listing query's `WHERE` and `ORDER BY`.
   The index does not include `id`, so rows sharing the exact same
   `created_at` are ordered by a small in-memory sort rather than the
   index alone. Correctness is unaffected: the query's `id DESC` tiebreak
   still produces a strict order.

The repository adapter (`repository/auditlog_db.go`) is hand-written SQL
against `*sqlx.DB`: named-parameter queries, `QueryRowxContext`/`StructScan`
for the `INSERT ... RETURNING`, `GetContext`/`SelectContext` for reads. No
query builder, no ORM.

## Tests

```bash
go test ./...
go generate ./...   # regenerate repository and service mocks
```

- `service/auditlog_service_test.go` - the ceiling-division `total_pages`
  math and the `actor_id`/`page` validation guards.
- `repository/auditlog_db_test.go` - the hand-written SQL against a real
  scratch Postgres: `Create`'s `RETURNING` round trip (including a
  non-trivial `metadata` map through the `jsonb` column) and
  `ListByActor`'s ordering/count.
- `audit_log_integration_test.go` - migration round trip; a full offset
  pagination walk over a few thousand fixture rows (including a forced tie
  on `created_at` to exercise the `id DESC` tiebreak) that must land every
  row exactly once with no gaps or duplicates, plus a past-the-last-page
  request; both endpoints' envelope and validation errors.

The repository and integration tests own the database. Run them against a
scratch Postgres, not one holding data you care about.
