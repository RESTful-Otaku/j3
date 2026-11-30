# J3 Architecture & Deployment Plan — Multi-DB, Turn-Key Hosting, Modularity

**Date:** 2026-11-29 · Companion to `docs/PRODUCTION_AUDIT.md`.
**Honesty contract:** this document separates **[IMPLEMENTED]** (in repo, green) from **[DESIGN]** (concrete proposal, not built) and **[EXTERNAL]** (needs external systems/accounts, not in-repo). Nothing here claims working Postgres/MariaDB/Mongo/etc. support that doesn't exist. Today J3 is **SQLite-first and fully green**; multi-DB is a **careful multi-phase refactor**, not a config flag.

---

## 1. Current reality (do not break it) [IMPLEMENTED]

| Concern | Today |
|---|---|
| Store | **pure-Go SQLite `modernc.org/sqlite`** (no CGO); single file; `internal/db`. |
| Open | `db.Open(path)`; DSN `?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_txlock=immediate`; `SetMaxOpenConns`. |
| Migrations | embedded `internal/db/migrations/NNN_*.sql`, sorted, **forward-only**, **single transaction**, `schema_migrations`. |
| Coupling | **`internal/api` calls `s.Store.*` with raw `database/sql` + SQLite SQL strings** (~62 files; `QueryContext`/`ExecContext`/`QueryRowContext`; `INSERT OR IGNORE`, `strftime`, `||`, `COLLATE`, `CHECK`, SQLite types, `PRAGMA`). **`internal/db` returns `*sql.DB`.** `awards.Reconcile(*sql.DB)`. `simulator`. |
| Determinism | pure-Go rules; same config+events→same result; `j3d stress verifyOK`; `j3d simulate`. |
| Offline | local replica + outbox; server authoritative. |
| Modes | **dev (`bun run dev` + `j3d reset/-seed`)**, **`J3_DEMO=1`**, **QA seeded**, **prod**, **docker `compose.yaml` + `qa-docker.sh`**, flavours. `J3_DB` path; `:memory:`. |
| Turn-key | `qa-docker.sh`, `scripts/db.sh`, `reset-app.sh`, `j3d reset/seed/reset/purge/rebuild`, `scripts/doctor.sh`. |

**Key finding:** J3 is **not** DB-agnostic. Switching DB is **not** a driver swap; it needs a **repository port + per-dialect adapters + schema translation + behavioural contract tests**. Doing it blindly would break the determinism guarantee. **Recommendation: stay SQLite default; add Postgres as the only first adapter**, behind `J3_DB_DRIVER`.

---

## 2. Why & when to add alternative DBs

SQLite is **already** production-grade for the actual J3 use case (single venue LAN box, offline-first, one portable backup file, deterministic). Alternatives only matter for **multi-instance cloud scale, HA, team access, managed hosting**. Requirements: **enterprise + offline + deterministic**.

### Sensible combinations (recommendations, not built) [DESIGN]
| Profile | Primary | Cache | Events | Search | Notes |
|---|---|---|---|---|---|
| **Dev (blank)** | SQLite `:memory:` / temp file | — | — | — | `j3d reset`; fastest. |
| **Dev (seeded)** | SQLite file `data/j3-demo.db` | — | — | — | `j3d reset -okami -full -seed`. |
| **QA** | SQLite (seeded snapshot) **or** Postgres | — | — | — | container; `qa-docker.sh`. |
| **Prod single-node/venue LAN** | **SQLite WAL** (default) **or** Postgres | optional Redis | optional event log | — | venue authoritative; one file backup. |
| **Prod cloud HA** | **Postgres** (managed) | **Redis** | **NATS/EventStore** optional | optional | multi-instance; needs shared rate-limit + SSE bus. |
| **CockroachDB** | CockroachDB (Postgres-wire) | Redis | — | — | global; uses PG adapter. |
| **Managed cloud** | **Supabase Postgres** / RDS / Cloud SQL | Supabase/Redis | — | pgvector optional | **[EXTERNAL]**. |
| **Document hybrid** | Postgres | Redis | — | — | **NOT recommended** for J3; see §3. |

### Per-DB realistic status [DESIGN + EXTERNAL]
- **PostgreSQL** — **first adapter target.** Postgres-wire; `pgx`. Needs dialect translation (`INSERT OR IGNORE`→`ON CONFLICT`, `strftime`→`to_char/now()`, type `AUTOINCREMENT`→`IDENTITY`, SQLite `||`, `COLLATE`, `PRAGMA` removed, `CHECK` mostly ok, `RETURNING`, transactional DDL semantics, `TEXT`→`TEXT`, `REAL`→`double precision`, `BLOB`→`bytea`, `JSON`/`jsonb`). **Realistic.**
- **CockroachDB** — Postgres-wire subset; **mostly reuse PG adapter**; note `SERIALIZABLE`, no `pg_advisory`, `LOCALITY`, `SELECT FOR UPDATE SKIP LOCKED` diffs. **Realistic-ish.**
- **MariaDB/MySQL** — separate dialect (`AUTO_INCREMENT`, `ON DUPLICATE KEY`, `NOW(3)`, `JSON`, `ENUM`, `COLLATE`, no `RETURNING` pre-10.5, `utf8mb4`); **needs full adapter.** **[DESIGN].**
- **Supabase** — hosted Postgres + Auth + Storage + Realtime + RLS. J3 has **own auth/RBAC + own SSE + own storage**; **use Supabase Postgres only**, don't adopt Supabase Auth; optional Realtime→our SSE. **[EXTERNAL].**
- **MongoDB** — **document model mismatch.** J3 is relational + `CHECK` + FK + `JOIN` + `schema_migrations`. Would require **schema redesign + repository rewrite + lose relational integrity**. **Not recommended.** If forced, use Mongo only for **non-authoritative side data**, not the event log. **[DESIGN].**
- **Redis** — **not a primary store** here. **Cache** (read cache), **shared rate-limit** (Phase 1 note), **SSE bus** for multi-instance, session store optional. **[DESIGN].** No data loss; SQLite/PG remains source of truth.
- **SpacetimeDB** — realtime DB + reducers; **architectural rethink**; J3 already has server-authoritative + SSE. **Not recommended** unless willing to port scoring into reducers. **[DESIGN].**
- **EventStoreDB** — **event-sourced.** J3 already emits `FightEvents` + audit + undo! Could **append event stream** + project read models. **Promising but large**: store `FightEvents`/audit in EventStoreDB, keep SQL for projections. **[DESIGN].**
- **Couchbase** — KV + N1QL + FTS; doc model; similar mismatch to Mongo. **Not recommended** as primary. **[DESIGN].**

**Bottom line:** **keep SQLite default; add Postgres adapter; treat Redis/NATS/EventStore as optional accelerators, never authority.** Skip Mongo/Spacetime/Couchbase/EventStoreDB-as-primary unless a redesign is accepted.

---

## 3. Required refactor to be DB-agnostic [DESIGN] (ordered)

1. **Repository port** `internal/storage`. Define narrow interfaces per aggregate (not one giant repo): `Events`, `Fighters`, `Fights`, `FightEvents`, `Categories`, `Disciplines`, `Brackets`, `Medals`, `Scheduling`, `Auth`, `Sessions`, `Invites`, `Audit`, `Notifications`, `Kata`, `Uploads`, `Settings`. Return domain structs, **no `*sql.DB`, no SQL strings in `internal/api`.**
2. **Adapters** `internal/storage/sqlite`, `internal/storage/postgres`, (`mariadb`). Shared `internal/storage/sql` helpers + **dialect** (`placeholder`, `now`, `insertIgnore`, `returning`, `upsert`, `like`, `collate`, `bool`, `json`, `pragma`).
3. **Schema per dialect.** Single canonical schema; **`migrations/{sqlite,postgres,mariadb}/NNN_*`.** `schema_migrations`. **Idempotent.** No SQLite-only `strftime/INSERT OR IGNORE/PRAGMA` in app SQL.
4. **No raw `sql.DB` leaks.** `awards.Reconcile` → take `storage.Tx`. `simulator` uses in-memory + interface. `db.Open` → `storage.Open(driver, dsn)`.
5. **Transactions** `storage.Tx(func(Tx) error)`. **`-race` + `stress.sh` + `SMOKE_FULL` + full `e2e` green per adapter.**
6. **Contract test suite** `internal/storage/storagetest` run **identically** against SQLite + Postgres + MariaDB (testcontainers/Podman). **Round-trip, edge, concurrency, `-race`, determinism, `j3d stress` per DB.** "maximum integrity."
7. **Config** `J3_DB_DRIVER={sqlite,postgres,cockroach,mariadb}` + `J3_DB_DSN` + `J3_DB_POOL_*`; safe `.env.example`; secrets not logged. **Default `sqlite`.**
8. **NOT skip:** keep SQLite golden tests; add PG golden; **`govulncheck` per adapter dep; SBOM**.

**Do NOT** rewrite everything in one PR. Phase it. Keep `main` green.

---

## 4. Turn-key hosting & deployment automation [DESIGN + EXTERNAL]

Goal: non-technical `j3d up` / `bun run deploy` → working production in minutes, free/cheap. Build on existing `qa-docker.sh`, `compose.yaml`, `reset-app.sh`, `doctor.sh`, `.env.example`, `VERSIONING`, `HOSTING`, `qa-docker`, `Dockerfile`, `web/Dockerfile`, `scripts/local-build.sh`, `release.sh`.

### 4.1 One entry point
```
j3d up [--profile=dev-seeded|qa|prod|lan] [--db=sqlite|postgres] [--target=local|docker|bare|vps|lan] \
       [--cloud=none|aws|azure|gcp|digitalocean] [--domain=...] [--https=...]
```
- **dev:** `j3d reset [-okami -full -seed]`, `j3d up`.
- **QA:** `bash scripts/qa-docker.sh full|light|okami|clean|dev` (already).
- **prod:** build images, `migrate`, `seed?`, start, health-gate `/readyz`, print URLs + admin one-time password. **zero-config defaults; safe `.env.example`; secret generation; no secrets in logs.**

### 4.2 Container/compose [partly IMPLEMENTED]
- `compose.yaml` profiles `dev|qa|prod`; `golang:1.27.4-alpine`→`alpine`; `oven/bun`→`nginx`; `golang` pinned; `bun install --frozen-lockfile`.
- **[DESIGN]** profiles: `sqlite`, `postgres` (+`postgres` service + volume + `PG*` + `J3_DB_DSN`), `redis`, `reverse-proxy` (Caddy/Traefik auto-HTTPS), `hardened`. One `docker compose up`.
- **[DESIGN]** `j3d reset`/`migrate` jobs; `J3_OWNER_*`; `J3_CORS_ORIGIN`; `J3_RATE_LIMIT*`; `J3_NOTIFY_WEBHOOK_URL`.

### 4.3 Bare-metal / LAN / VPS [DESIGN]
- single Go binary `j3d`; `scripts/install.sh` (detect OS, install, create `j3` user, `systemd` unit `j3.service`, dirs, `.env`, firewall hint, `j3d reset`, `readyz` check). **systemd** + `restart=always`. Nginx/Caddy reverse proxy + TLS. **offline LAN** (no internet) mode. `scripts/doctor.sh` extended.
### 4.4 Cloud one-shot [DESIGN + EXTERNAL]
Generate **Terraform** + **cloud-init** + `docker compose`, minimal + free-tier:
- **AWS:** EC2 `t4g.small` (or Lightsail/Fargate) + EBS + `docker compose`; optional RDS Postgres; S3 uploads. `terraform/aws`.
- **Azure:** `B1s` VM / Container Apps + managed disk; optional PostgreSQL Flexible. `terraform/azure`.
- **GCP:** `e2-micro` (free) / Cloud Run + persistent disk; optional Cloud SQL; GCS. `terraform/gcp`.
- **DigitalOcean:** `s-1vcpu-1gb` Droplet + Volume; optional Managed Postgres; Spaces. `terraform/digitalocean`.
- **Docker bare metal:** `scripts/deploy-docker.sh`. **Multi-stage image**, `HEALTHCHECK`, `VOLUME`, non-root, read-only FS, `cap_drop`, `no-new-privileges`.
**"simplest most free or very cheap affordable setup"** = **SQLite single container** on free-tier VM/LAN + Caddy auto-HTTPS; **no managed DB required**. Cloud adapters optional.

### 4.5 Ops automation
**build** (`CGO_ENABLED=0 -trimpath`, pinned, **reproducible**, SBOM `syft`, **`govulncheck`+`trivy`+`gosec` in CI**, signed `cosign` optional); **test** (`go test ./cmd/... ./internal/...`, `-race`, `svelte-check`, unit, storybook, **124 E2E + axe**, smoke `SMOKE_FULL`, `stress.sh`, `load.sh`, `check:workflows`, type-parity, `govulncheck`, `bun audit`); **migrate** auto on start; **seed** optional; **logging/metrics** `slog`+`X-Request-ID`+`/metrics`+`/readyz` (+Grafana/Prometheus compose **[DESIGN]**); **reset/purge/reseed**; **backup** (`j3d db:backup`, Litestream→S3 for SQLite **[DESIGN]**; `pg_dump`); **`j3d doctor`**. Keep **`check:workflows` free-only CI**.

---

## 5. API contract standardization & hardening [mostly IMPLEMENTED; residuals]

**Already:** OpenAPI 3 → generated TS; **route-parity + 401 tests**; `X-Content-Type-Options`, **CSP/HSTS/`X-Frame-Options`/`Referrer-Policy`**; **CORS prod-only**; `recover()` no-stack-leak; **`slog`+`X-Request-ID`+`/metrics`+`/readyz`**; **`DisallowUnknownFields`+1MiB**; **`internal/validate`**; **rate limiting**; **RBAC + per-contest**; **session 192/128-bit + 12h + live re-read + rotation + revoke + logout-all + forced-pw**; **`Idempotency-Key`+`idempotency_keys`**; **`http.DetectContentType`+re-encode PNG+`maxImagePixels`**; **audit**; **`state.changed` SSE**; **offline outbox**; server-authoritative; **deterministic**.

**Residuals (Phase-1/2 tracked):** Content-Type check + **422 field detail** + uniform `validate`; shared-store rate limit; `style-src` CSP; `pprof`; `SMOKE_FULL` in CI. **[not blocking]**

---

## 6. Offline-first maximum integrity + sync [partly IMPLEMENTED]

**Server = single source of truth.** Offline: last-known-good read cache (not masking auth); `j3-write-outbox`; **idempotency**; reconnect → `online`→`flushOutbox` + `state.changed`→refetch + `scheduleOutboxRetry`; **push local then pull fresh**; reconciliation deterministic; **no fake local authority**. **Residual:** explicit **re-sync test** + pending/failed UX (M-03/M-02). **[DESIGN].** For multi-instance server, **shared SSE bus + shared rate-limit + shared idempotency** (Redis) **[DESIGN].**

---

## 7. Folder / module restructure proposal [DESIGN] (non-breaking, phased)

Current `internal/{api,auth,awards,config,db,rules,seed,simulator,techniques,units,validate}` + `web/src/{lib,routes,...}` + `cmd/j3d`. **Already separated pure `rules` vs `api`.**

Recommended **modular monolith** (don't over-split; keep green):
```
backend/
  cmd/j3d                 # thin main
  internal/
    domain/               # pure types (was rules/* shared)
    rules/                # scoring/tie-break/brackets/seeding (pure, fuzzed)   [keep]
    storage/              # PORTS + sqlite/postgres adapters + migrations + storagetest [NEW]
    api/                  # HTTP transport only -> app services                 [thin]
    app/                  # use-cases/services (event lifecycle, scoring, medals...)
    auth/                 # roles/sessions/invites/password
    awards/ medals...
    notify/ audit/ uploads/
    obs/                  # slog + metrics + request-id + recover
    platform/config/      # env + validation + secrets
  api/openapi.yaml        # contract
  migrations/{sqlite,postgres}/...
web/                      # SvelteKit (already modular lib/ + routes/)
  src/lib/{api,components,...}; routes/(groups)
scripts/ → scripts/{build,deploy,qa,db,release,cloud}
docs/ → docs/{architecture,deployment,api,...}
```
**Rules:** ports/adapters; pure domain; no SQL in `api`; `app` orchestrates; **don't break generated types**; **incremental `git mv`, keep `go test`+124 E2E green per step**. **Not a big-bang rename.**

---

## 8. Phased multi-stage action plan

**Phase A — stop & verify** [partly done]: keep SQLite green; `PRODUCTION_AUDIT` + this doc; **no blind DB swap**.
**Phase B — storage port:** `internal/storage` interfaces; SQLite adapter extracted from `internal/api` SQL; **no behaviour change**; `storagetest`; `-race`+E2E+`stress` green. **STARTED:** `internal/storage` **ports** (`DB`/`Tx`/`Queryer`/`Execer`/`Rows`/`Row`/`Result`, `Migrate`/`Tx`/`Ping`/`Driver`/`Close`, no `*sql.DB` in the port); **`internal/storage/sqlite`** verified adapter over existing `internal/db`; **`internal/storage/storagetest.RunContract`** DB-agnostic contract suite (Migrate/Ping/CRUD/ErrNoRows/RowsAffected/**Tx commit + rollback**) run **`-race` green**. **`db.OpenDriver`** + `J3_DB_DRIVER`. **Remaining:** move `internal/api` off `s.Store.*` + inline SQL onto ports incrementally, no big-bang; keep green. **First endpoint migrated:** `/readyz` → `s.Storage.Ping`; `sqlite.Wrap(existing)` exposes current `*db.DB` as `storage.DB` (no second handle); `Server.Storage` added alongside `Server.Store`. **127 sites remain.**
**Phase C — Postgres adapter:** `J3_DB_DRIVER=postgres`; dialect + `migrations/postgres`; **`storagetest` both DBs**; concurrency `-race`; keep SQLite default. (Cockroach via PG.)
**Phase D — optional accelerators:** Redis cache + shared rate-limit + shared SSE + shared idempotency; Litestream→S3; EventStoreDB append for `FightEvents`/audit projection **[optional]**. (Mongo/Spacetime/Couchbase only if redesign accepted.)
**Phase E — turn-key deploy:** `j3d up`; `scripts/install.sh` + systemd; `compose` profiles; `scripts/deploy-*`; **Terraform AWS/Azure/GCP/DO**; Caddy HTTPS; cloud-init; `reset-app`; `doctor`.
**Phase F — ops/security:** CI `govulncheck/trivy/gosec`, **SBOM**, `cosign`, reproducible, scanning, `SMOKE_FULL`+`stress`+`SMOKE`, **Prometheus/Grafana**, `/metrics`, **rate-limit shared**, backup/restore drill.
**Phase G — modularity:** phased `git mv` into `backend/`+`app`+`storage`, `scripts/` split, keep green.
**Phase H — domain externals [EXTERNAL]:** payments/waivers, VAR, full translation, real notification delivery, hardware.

---

## 9. Honest scope for THIS submission

- **[IMPLEMENTED]**: §1 + §5 hardening + §6 partial + turn-key SQLite + Podman + Android QA + `govulncheck/bun audit clean` + `go1.27.4` + `schema_migrations` + `awards` tests + `Idempotency-Key`. **Phase B started:** `internal/storage` ports + `storage/sqlite` + `storagetest` contract (`-race`) + `OpenDriver`. All gates green.
- **[DESIGN]**: multi-DB (§2-§3), turn-key cloud (§4), modularity (§7), phased plan (§8). **No working Postgres/MariaDB/Mongo/Cockroach/Supabase/EventStoreDB/Redis-as-primary.**
- **[EXTERNAL]**: AWS/Azure/GCP/DO accounts + provisioning; managed DBs; Supabase; external payments/VAR/translation/delivery/hardware; not "free" guarantees.
- **I will not** commit a half-working multi-DB backend. The **complete understanding + action plan** is recorded here to implement safely, keeping `main` green and `PRODUCTION_AUDIT.md` honest.

See `docs/PRODUCTION_AUDIT.md`, `docs/DOCKER.md`, `docs/DB.md`, `docs/HOSTING.md`, `docs/OFFLINE_SYNC.md`, `docs/API.md`, `AGENTS.md`.
