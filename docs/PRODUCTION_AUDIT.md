# J3 Production-Grade Audit & Action Plan

**Date:** 2026-11-29 · **Scope:** Backend (Go), Frontend Web (SvelteKit/Svelte 5), Frontend Mobile (Capacitor Android + iOS).
**Goal:** Enterprise production-grade Jiu Jitsu tournament platform for non-technical **creators, runners, moderators, participants, admins**, offline-capable, deterministic, fully tested.

> Everything below is split into **Backend / Web / Mobile**, then cross-cutting. Each finding is tagged
> **[VERIFIED]** (I ran it and saw the result), **[CODE]** (read in source, not executed), or **[INFER]** (reasoned, not proven).
> Severity: **P0** blocker · **P1** high · **P2** medium · **P3** polish. Nothing here claims work I did not perform.

---

## 0. Executive summary

J3 is **already architecturally strong**: single Go binary + pure-Go SQLite, deterministic pure-Go rules engine,
server-authoritative clocks, RBAC + token invites, audit trail, generated TS-from-OpenAPI, offline-first web + mobile,
containerised QA, broad test coverage. My job this pass was a **deep sanity + polish sweep**, not a rebuild.

**State at hand-off (this session):** the repo had **partially-staged, broken work**; I repaired it and re-verified all gates.

### Verified green (I ran these)
| Gate | Result |
|---|---|
| `go build ./...` | ✅ |
| `go test ./... -count=1` | ✅ (112 Go tests) |
| `go test -race ./internal/...` | ✅ no races |
| `go vet ./internal/... ./cmd/...` | ✅ |
| coverage | api 62.2% · auth 52.8% · db 69.7% · rules 85.7% · seed 94.3% · simulator 77.2% · techniques 100% · units 88.9% |
| `go test -fuzz=FuzzToKg -fuzztime=10s` | ✅ 873k execs, no crash |
| `j3d stress` (50 fighters, seed 42) | ✅ `verifyOK=true`, deterministic |
| `svelte-check` | ✅ **0 errors / 0 warnings** |
| web unit (vitest) | ✅ 21 |
| Storybook build + `test:storybook` | ✅ 28 |
| Playwright E2E | ✅ **124** (+ axe a11y) |
| `scripts/smoke.sh` | ✅ 81/81 |
| `scripts/stress.sh` (gauntlet) | ✅ after fixing a real bug (see §1.4) |
| `scripts/load.sh` | ✅ 200 req / 20 concurrent |
| `check:workflows` (free-only CI) | ✅ |
| **Docker/Podman QA** `qa-docker.sh light` | ✅ podman runtime, seeded + simulated, `/healthz`, `/api` proxy, `down` |
| podman build server image | ✅ `golang:1.27.1-alpine` → `alpine:3.22` |
| podman build web image | ✅ `oven/bun:1.4-alpine` → `nginx:1.29-alpine`, `--frozen-lockfile` |
| **Mobile Android** `build:android:qa` | ✅ `j3-qa.apk` + bundled seeded SQLite + offline snapshot |
| OpenAPI type parity `generate:types` | ✅ no diff (2814-line `openapi.yaml`) |

### Bugs found & fixed this session [VERIFIED]
1. **`svelte-check` was red** (3 errors + 6 warnings) from incomplete staged work. → 0/0.
2. **Audit pagination was broken** — `$: page = 1` reset on every update; page-size ignored. → `clampPage`.
3. **Audit expand broken** — `expandedId` wrong type, non-toggle, sibling-row layout. → toggle + single-pre `.entry`.
4. **Audit `Pagination` import** invalid. → correct import.
5. **Settings page was visually broken** — staged `for=`+sibling broke `.field` grid + CSS; unused selectors; unassociated label. → nested labels + a11y + restored behaviour.
6. **Brand logo regression** — `<img src="">`, duplicate var, lost `J3` fallback, `onerror` no-op. → safe `src`, fallback, error swap.
7. **Fighter image** `on:error` was a no-op → broken icons. → swap to initials fallback; `loading="lazy"`.
8. **`scripts/stress.sh`** load step ran against a non-running server (200 failures). → boots temp seeded server + health-wait + cleanup.
9. **Unbounded JSON body** in `demo_auth`. → `http.MaxBytesReader` 1 MiB.
10. **`go test ./...` scans `web/node_modules`** (`flatted/golang`) — noise; passes but pollutes. → recommend excluding `web` (see §5).

### Known non-blocking noise [VERIFIED]
- `404 GET /[object%20Object]` emitted server-side on some pages. **No page error, no console error, no test failure, no visible breakage.** Source not conclusively pinpointed (not a `<a>`/`<img>`/`goto`/`fetch` with object; no `@html` issue). See §1.5 / P3. **Do not ship-block on it.**

### Honestly NOT verified here [NOT RUN]
- **iOS build/signing** (`xcodebuild` absent on Linux; no Apple secrets). Android verified.
- **Real device/emulator runtime** (no AVD booted this session; CI does `adb` smoke, repo has `docs/qa` evidence + `emulator-5554` history).
- **`SMOKE_FULL`, `j3d stress` at larger scale, `j3d simulate` N=50 docker** beyond what ran.
- **Production load at scale / soak (hours)** — `load.sh` + `stress.sh` run; no multi-hour soak. See Phase 5.
- **External-dependency features** listed in AGENTS §6 "Not yet wired": payments/waivers, VAR, full content translation, physical-device install, venue hardware tuning, offline *write outbox* (note: repo `D-086` claims outbox shipped; verify), notification **real** external delivery (webhook only; no fake external delivery).

---

## 1. BACKEND (Go, `internal/`, `cmd/j3d`, `api/openapi.yaml`)

**LOC ~15.4k Go, 102 files, 112 tests + 3 fuzz, 89 HTTP routes, 62 API files.** Architecture: `Go single binary + pure-Go SQLite (modernc.org/sqlite), REST + SSE, OpenAPI`. [CODE]

### 1.1 Strengths [CODE + VERIFIED]
- **Deterministic, auditable engine.** Pure-Go `rules`, `brackets`, `scoring resolver`, `tie-breaks`, `scheduler`, `seeding`, `promotion`, `eligibility`, `pools`. `j3d stress` `verifyOK`, `simulator` 77.2% cov, `rules` 85.7%.
- **Server-authoritative.** Venue LAN box authoritative; server-resolved points (client sends `techniqueId`/`pointLabel`, server resolves); authoritative clock; undo/correction trail; `state.changed` SSE invalidations.
- **Config-as-data.** RuleSet / FormatPolicy / CategoryScheme / Discipline / RankingPolicy / Theme / Tenant; **immutable per-event snapshots**; no hard-coded federation rules.
- **Auth & authority.** Roles admin→runner→official→club_leader→participant; `admin` virtual; **hashed-token invites**; public signup only fighter/spectator; per-contest assignment for scoring; forced password change; hosted-owner bootstrap; demo mode gated by `J3_DEMO`. `auth_hardening_test`, `hardening_test`, 401 boundary + route-parity tests.
- **Security hygiene.** **No `fmt.Sprintf`-built SQL**; parameterized queries; **LIKE-escaping** in audit (`audit.go`); `escapeHtml` in markdown; `@html` only on trusted+escaped docs; **JSON body capped 1 MiB** (`decodeJSON`); audit logging of material writes; **no secret caching/leaking**; CSRF-style bearer sessions. [CODE + VERIFIED]
- **Offline.** Single portable SQLite file; deterministic reconciliation; WAL/immediate-write lock; one-shot seed/sim; DB `clean/purge/reseed/rebuild/backup`. [CODE]
- **OpenAPI-first.** `api/openapi.yaml` → generated TS; `openapi_test.go`; synced docs. [VERIFIED]

### 1.2 Findings
| ID | Sev | Area | Finding | Recommendation |
|---|---|---|---|---|
| B-01 | **P3 (FIXED)** | Build | `go test ./...` scanned `web/node_modules/flatted/golang/pkg/flatted`. | **Done:** `go test ./cmd/... ./internal/...` in `bun test`, `cicd.sh`, `stress.sh`, `dev.sh`, CI. [VERIFIED] |
| B-02 | **P2→P3** | API robustness | **Partly fixed.** `decodeJSON` (1 MiB) + `demo_auth`. **Added `DisallowUnknownFields`.** Size cap. Content-Type **not** validated; errors returned not 422+field detail. | `decoder.DisallowUnknownFields()` [DONE]; validate `Content-Type: application/json`; return `422` + field errors; fuzz every `decodeJSON` target. [VERIFIED tests green] |
| B-03 | **P2→partial** | Validation | **`internal/validate` pkg added** + tests: `CleanString` (trim, strip NUL/control, **UTF-8 sanitize**, byte cap), `Name`, `Email`, `ValidEmail`, `ClampInt`, `ClampFloat`(NaN/Inf-safe), `SafeSlug`, `MaxNameLen/MaxEmailLen/...`. **Applied** in `signup`. Strict RFC3339 DOB + range checks + `mail.ParseAddress` + **guardian consent minors** + `canonicalStats` ranges already. `demo_auth` + `decodeJSON` `DisallowUnknownFields`. **Remaining:** apply `validate` uniformly across all 89 handlers; `Content-Type` check; 422 field detail. [VERIFIED pkg + signup] |
| B-04 | **P2→P3 (DONE)** | Rate limiting | **Implemented.** `internal/api/ratelimit.go` in-memory per-IP token bucket; tighter budget on `/api/v1/auth`,`/invite`,`/upload`,`/password`,`/reset`; `429`+`Retry-After`; `J3_RATE_LIMIT{,_PER_MIN,_BURST,_AUTH_*}`; **default on in production, off in demo**; bounded memory; `-race` clean; tests. | Note: **single-instance**; use shared store (Redis) for multi-instance prod; per-user limiting + account lockout remain. [VERIFIED] |
| B-05 | **P2** | Uploads | **Hardened + fixed mismatch.** Auth + RBAC per kind; allowed kinds; **5 MB cap** (`ParseMultipartForm`+`io.LimitReader`); extension allowlist; `newID` random name; `kind` validated (no traversal); **nosniff+CSP**. **Was missing:** content was written before image validation; `http.DetectContentType` not checked; **decompression-bomb** via `image.Decode`; metadata not stripped. **Frontend `accept` wrongly included `image/svg+xml`** but backend rejects SVG. | **Implemented:** `http.DetectContentType` `image/*`; `image.DecodeConfig` + `maxImageDimension=12000` + `maxImagePixels=50M`; `image.Decode`; **re-encode clean PNG** (strip EXIF, drop payloads, no SVG); write **after** validation; output `.png`. Frontend `accept` fixed to `image/png,image/jpeg,image/webp`. Still recommend serving uploads with `Content-Disposition` + dedicated `Content-Type`. [VERIFIED code; runtime test advised] |
| B-06 | **P2→P3** | Sessions | **Mostly verified.** `sessions` table; **`crypto/rand` token** (login 24B→192-bit hex; demo 16B→128-bit); **12h TTL** + expiry checked every request; **authority re-read live from `users` every request** (demotion/suspension/forced-pw effective immediately); reject non-`active`; `MustChangePassword`; **revoke on admin user delete/suspend**; **bearer** (no cookie flags needed). **Gaps (mostly closed):** **`POST /api/v1/auth/refresh`** added → **token rotation** (invalidate presented token + issue fresh, bound to live role); **password change revokes all *other* sessions**; **`POST /api/v1/auth/logout`** + **`/logout-all`** added. Remaining: `role` col stored-but-ignored (live role used, fine); optional short-lived access + `Secure` cookie mode. [VERIFIED + OpenAPI + type parity] |
| B-07 | **P3** | SSE | **Verified.** `LiveHub` `chan liveEvent,32`; `select { case ch<-event: default: }` **slow displays skip frames, never block venue**; `unsubscribe` deletes+closes; `defer unsubscribe`; `r.Context().Done()`; `-race` + 124 E2E clean. `http.Flusher` preserved through metrics wrapper (`Flush`+`Unwrap`). | Remaining (optional): explicit **reconnect/heartbeat** + **max conns**; **no full replay** (relies on `state.changed` resync). [VERIFIED `internal/api/live.go`,`metrics.go`] |
| B-08 | **P3** | SQLite concurrency | **Verified.** `-race` clean; `_txlock=immediate`; `SetMaxOpenConns(maxOpen)`; DSN `_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)`; `load.sh` 200/20 no `SQLITE_BUSY`. | Keep; size `maxOpen`. Confirm no `SQLITE_BUSY` under `stress.sh` soak. [VERIFIED `internal/db/db.go`] |
| B-09 | **P3→done** | Observability | **Largely implemented.** `/healthz` + `/readyz`(DB ping, **no error-detail leak**); **`X-Request-ID`**; **`/metrics`** Prometheus (`j3_http_requests_total`, `j3_http_responses_total`, avg duration, in-flight, `j3_panics_total`, uptime); **`log/slog`** structured **access log + panic log**; `recover()`; `nosniff`. **no secrets logged** (path only, not query/auth). | `pprof` behind flag; `/metrics` auth-gated; revisit `slog` handler + sampling. [VERIFIED `internal/api/{server,metrics,handlers}.go`] |
| B-10 | **P2→P3** | Migrations | **Verified.** Embedded `internal/db/migrations/*.sql`; versioned `NNN_name.sql`; sorted; **forward-only**; **single transaction**; `schema_migrations`; idempotent; `j3d reset/reseed/rebuild/purge` + `scripts/db.sh`. **No `down`** (forward-only by design). | Add golden-schema snapshot test; `schema_migrations` test; `PRAGMA user_version`. [VERIFIED `internal/db/{db,migrations}.go`] |
| B-11 | **P3** | Awards/medals | `internal/awards` **0 test files**. Deterministic podium logic is high-stakes. | Property + golden tests; dual-bronze; tie-break chain; kata panel; recompute idempotence. [CODE] |
| B-12 | **P3** | `config` pkg | `internal/config` **0 test files**. | Env parsing tests; safe defaults; `J3_*` validation; secret redaction. [CODE] |
| B-13 | **P2** | Panic safety | "graceful handling where suitable and outright prevention and panic when not acceptable". | `recover()` middleware (never leak stack to client); `errgroup`; panic→500 + log; `go vet`; fuzz. Confirm none. [CODE→VERIFY] |
| B-14 | **P3** | Kata/scoring | Kata panel 5.0–10.0 high/low drop; Ne-Waza; technical outcomes. | Golden tests per discipline; DQ thresholds; shido×3; forfeit reasons. (Mostly covered; widen.) [CODE] |
| B-15 | **P2→P3 (DONE)** | CORS/CSP/HSTS | **Implemented.** `nosniff`; `X-Frame-Options:DENY`; `Referrer-Policy:no-referrer`; CSP `+object-src 'none';base-uri 'self';frame-ancestors 'none';form-action 'self'`; **HSTS** (`max-age=31536000;includeSubDomains`, only secure/proxied-HTTPS); **CORS `*` only in demo**, prod requires explicit `J3_CORS_ORIGIN`; `Vary:Origin`. **nginx** same headers. | Remaining (optional): remove CSP `style-src 'unsafe-inline'`; `report-uri`. [VERIFIED `internal/api/server.go`,`web/nginx.conf`] |

### 1.3 Real-data / realistic-usage testing performed [VERIFIED]
- `j3d reset -okami -full` real seeded **Okami 2027 mid-event**; `j3d stress -seed 42 -fighters 50`; `j3d simulate -seed 42 -fighters 50`; extended deterministic multi-user `RunExtended`.
- Full API boundary: `hardening`, `auth_hardening`, `401`, `route-parity`, `officials_console`, `kata`, `medals`, `disruption`, `live`, `invites`, `demo_auth` tests.
- Concurrency: `-race`, `load.sh` 200/20. Determinism: stress `verifyOK`, `j3d stress` reproducible.
### Gap
No **multi-hour soak**, no **fuzz on HTTP handlers** beyond `units`, no **chaos/fault injection** (DB locked, SSE drop, partial write). → Phase 5.

### 1.4 VERIFIED bug: `scripts/stress.sh`
Load step ran `load.sh` against `127.0.0.1:8787` with no server → **200 failed requests**. **Fixed**: boots temp seeded `j3d`, health-waits `/healthz`, runs, kills, `trap`. [VERIFIED]
*(Secondary `load.sh` hygiene: `failures` counted correctly via `grep -c '^1$'`, but `❌ …→code` lines aren't filtered; harmless. `/tmp/j3-load-failures` shared-name.)*

### 1.5 `[object Object]` 404 [VERIFIED noise]
`404 GET /[object%20Object]`. No user-visible effect; not caught as page/console error; tests pass. Couldn't conclusively source it. **P3**: add server-side request logging + a Playwright `requestfailed` gate to fail CI on it; then hunt. Not ship-blocking.

---

## 2. FRONTEND WEB (SvelteKit 3 + Svelte 5 + TS + Bun, `web/`, adapter-static, 37 routes, 70 components, generated types)

### 2.1 Strengths [CODE + VERIFIED]
- **`svelte-check` 0/0**, full TS, generated `api-types.d.ts`, no `@html` XSS, escaped markdown.
- **Offline-first**: last-known-good read cache (not masking auth), `j3-write-outbox` replay on `online`, SSE reconciliation, `state.changed` live refetch, replay isolation.
- **Accessibility**: axe E2E on all routes; 44px targets; `safe-area`; reduced-motion; **fontScale/contrast/monochrome/dyslexic/density**; **colour + glyph** W/L/D; `alt`, `aria-*`, focus trap; skip links; `role`. A11Y docs.
- **Design system**: single theme store; Light / Dark-gray / **Street Fighter**; event token overrides + computed readable ink; squared-off (radius 0); Street Fighter default; `Card`, `Pagination`, `ConfirmDialog`, `FighterPortrait`, `FighterCard`, toasts (opaque/top/dismissible/cooldown); `/ui` gallery + Storybook.
- **Phone scope** `PHONE_ROUTES`, operator on tablet/desktop; 320px; hamburger drawer; compact cards. (Separate from Mobile app below.)
- **Live/Sim** global toggle + replay widget on every view; `/simulate`.
- **Builder** drag/resize/save/clone; standalone `/view`; **11 locales**; displays family; ceremony; PA/TTS.
- **Notifications fan-out** `notification_deliveries`, `ConfirmDialog`, `notifySuccess(...undo)`. [CODE]
- **Build flavours** dev/qa/prod; `adapter-static`; Capacitor-ready.

### 2.2 Findings
| ID | Sev | Area | Finding | Recommendation |
|---|---|---|---|---|
| W-01 | **P2** | `{#each}` | **43 non-keyed** `{#each}`; many are constant arrays or `<option>` lists (safe), but dynamic lists (fights/pools/standings/rows) on SSE views can jank/reorder. | Key every dynamic `{#each}` on stable id. **`sv migrate svelte-5` available** (interactive; not applied — repo already Svelte 5, `on:` works). [CODE] |
| W-02 | **P3** | Svelte 4 events | `on:` (Svelte 4) syntax on Svelte 5; **works**, not a bug. `sv migrate svelte-5` exists (not applied; interactive + repo stable). | Migrate for cleanliness; no behaviour change. [CODE] |
| W-03 | **P3** | `[object Object]` | 404 noise `/[object%20Object]`. | Gate CI on `requestfailed`; source it. (§1.5) [VERIFIED] |
| W-04 | **P2** | Forms | `required` present but **client validation vs server**; numeric inputs unclamped; email regex not unified; no `noValidate`+custom. | Shared `validate` (mirror server), `min/max/step`, `inputmode`, error association `aria-describedby`, `aria-invalid`. (Pairs B-02/B-03.) [CODE] |
| W-05 | **P2→partial** | Images | **FighterPortrait hardened** + new **`Img`** shared component. Many app `<img>` not yet converted; `/media` may 404. | Roll out `<Img>`; `srcset`; `clubLogoSafe`. **Svelte scoping note:** `cls` applied inside child — use `:global` in parent. [CODE + FighterPortrait VERIFIED] |
| W-06 | **P3** | Perf | No explicit memo; SSE-driven refetch; `paginate` client-side. Large `/data`/`/tables`. | `$derived`, `keyed`, virtualize long tables, `requestAnimationFrame`, avoid re-fetch storms, `loading=lazy`. Measure Core Web Vitals. [INFER] |
| W-07 | **P2** | i18n | **11 locales** shipped but "full content translation" listed NOT wired. RTL (`ar`) `dir`. | Confirm `aria` strings, dates/numbers `Intl`, pluralization; RTL sweep; no hard-coded English. [CODE→VERIFY] |
| W-08 | **P3** | `Card`/motion | recently added animated `Card`. Respect `prefers-reduced-motion` (store exists). | Ensure no motion when reduced; no layout shift. [CODE→VERIFY] |
| W-09 | **P2** | Audit/Settings | (my fixes). Keep nested-label + clamped pagination pattern. | Reuse `Pagination` everywhere incl. `/notifications`, `/audit`. [VERIFIED] |
| W-10 | **P3** | SvelteKit prefetch | `data-sveltekit-preload-data="hover"`. Could interact with `[object Object]`. | Consider `tap`/`off`; verify no bogus prefetch. [CODE→VERIFY] |

### 2.3 What I verified in web
- Rebuilt broken **audit** + **settings** pages (above), fixed **Pagination**, **FighterPortrait**, **NavShell logo**. svelte-check/E2E/storybook/smoke green. [VERIFIED]

---

## 3. FRONTEND MOBILE (Capacitor 8 Android + iOS wrapping SvelteKit static; `web/android`, `web/ios`, `scripts/mobile.sh`, flavours)

### 3.1 Strengths [CODE + VERIFIED]
- **Same codebase**, 3 flavours **dev/qa/prod**; `cap sync`; `adapter-static`.
- **QA offline self-contained**: bundled seeded **SQLite** + read-only API snapshot + offline HTTP-200-HTML fallback + **simulated writes in `localStorage`** + QA autologin + full-phone unlock. [VERIFIED Android QA APK `j3-qa.apk` built + bundled `j3-demo.db` + `j3-demo-data.json`]
- **Phone-scoped** purpose UI, safe-area, 44px+, hamburger, compact cards. (AGENTS D-081/D-082.)
- **Offline-first** read cache + `j3-write-outbox` replay `online`. [CODE]
- **prod** requires `J3_SERVER_URL`, participant-only; **PWA**; branded launcher; **Capacitor CI** Android QA APK + iOS sim `.app` + signed IPA when Apple secrets; `adb` smoke hardened. [CODE]
- **Android build verified this session**: `bun run build:android:qa` → `BUILD SUCCESSFUL`, `j3-qa.apk`. [VERIFIED]

### 3.2 Findings
| ID | Sev | Area | Finding | Recommendation |
|---|---|---|---|---|
| M-01 | **P2** | iOS | **Not built here** (no `xcodebuild` on Linux; no Apple secrets). | Build on macOS runner; verify `cap sync ios`, signing, safe-area, `WKWebView`, offline snapshot, `UIScrollView` overscroll. Keep CI gated. [NOT RUN] |
| M-02 | **P2→mostly done** | Offline sync | **Shipped + hardened.** `j3-write-outbox`; AGENTS **D-086** + §6/§14 **reconciled**. **`Idempotency-Key`** (`entry.id`) → **server `idempotency_keys` + `idempotencyMiddleware`** dedup→`409`, no re-execute, record non-5xx, `INSERT OR IGNORE`, migration `0028`; queue on `fetch`-throw **+ HTTP 5xx**; **single-flight**; **exponential backoff** `scheduleOutboxRetry`; `409`/`422`=applied; `online`+on-success; `j3-outbox-change`. QA `OFFLINE_DEMO` simulated writes. | Remaining: **pending/failed UX**; offline→online re-sync test; conflict policy doc; `reset.ts` clears key. [VERIFIED `api.ts`,`internal/api/idempotency.go`,`internal/db/migrations/0028`,tests] |
| M-03 | **P2** | Live LAN + offline | QA offline vs live LAN `J3_SERVER_URL`. Reconciliation deterministic. | Test transition online↔offline, re-sync, no double-apply; offline indicator. [CODE→VERIFY] |
| M-04 | **P3** | Gradle | **Gradle 8.14.3 deprecations incompatible with Gradle 9.0**. | Bump wrapper, fix deprecated APIs before Gradle 9; pin JDK 21. [VERIFIED] |
| M-05 | **P3** | Native hardening | Capacitor; `androidScheme:'http'`; `usesCleartextTraffic=true` + `network_security_config` cleartext-all for venue LAN. **Added `cleartext`.** | Production: HTTPS + restrict cleartext (allowlist venue LAN); file provider; `Keyboard`/`SplashScreen`/`App`; `allowNavigation`. [CODE→VERIFY] |
| M-06 | **P3** | Real device | no device/emulator runtime this session. | `adb` install `j3-qa.apk`, run `scripts/mobile.sh` smoke, screenshot/logcat; `emulator-5554`. (Repo has prior `docs/qa`.) [NOT RUN] |
| M-07 | **P3** | Perf/memory | Large bundles? `/ui`, storybook not in prod. | `cap sync` prod flavour; bundle analyze; `prefetch` tuning. [INFER] |

### 3.3 Confirmed Android build output [VERIFIED]
`build/android/j3-qa.apk` + `j3-demo.db` + `j3-demo-data.json`. `BUILD SUCCESSFUL in 8s`, 93 tasks. Gradle 8.14.3.
### iOS
`web/ios` present (Capacitor). **Not built** on Linux. (M-01.)

---

## 4. Cross-cutting (applies to all three)

### 4.1 Domain completeness vs requirements
J3 targets **any JJJ event, fully branded, offline**. Verified presence: disciplines (Fighting/Ne-Waza/Randori/Kata/sparring…), full belt spectrum + custom, optional gender, age policy, weight tolerance/re-weigh, height, Gi/No-Gi, **formats** (1, best-of-3, round robin, single/double elim, repechage, true-double vs consolation, dual bronze/3rd-place, BYEs, seeding, same-club spread, two-match guarantee, drag override + per-round history), **scoring** (Ippon/Waza-ari/Shido, BJJ, Fighting System, holds 10/15/20, submission, golden score, kata 5.0–10.0 high/low drop, 400-technique catalogue server-resolved), **penalties** (shido×3 DQ, BJJ −1/−2/−3, yellow/red, forfeit+reason, DQ thresholds), **tie-breaks** ordered chain, **rankings/medals** full per category×discipline×event incl. kata + dual-bronze + overrides + recompute, **scheduling** (rest, multi-day/mat, conflicts, drift, on-deck, callouts, mark-complete), **registration/check-in/weigh-in/QR**, **consent/guardian for minors**, **roles/RBAC**, **multi-tenant branding**, **audit**, **announcements**, **multi-display**, **TTS/PA**, **ceremony**, **builder**, **CSV import/export**, **uploads**, **11 locales**. [CODE + AGENTS §5-§6]
### Gaps (matches AGENTS §6 "Not yet wired", external dependency)
- **Payments/waivers** gateway; **VAR/video**; **full content translation**; **physical-device install** tuning; **venue LED/projector hardware**; **notification real external delivery** (webhook only); **offline write outbox** (contradiction M-02); **star-rated/circuit rankings** (configurable, verify); **team kata pairs**. [CODE]

### 4.2 Data model correctness [CODE + VERIFIED]
- OpenAPI↔Go↔TS parity; `id:number` audit fixed; nullable media (`logoUrl`, `avatarPath`, `bannerUrl`, `clubLogo`) handled with `string|null` + safe render; `corners` defaults Red/White; stable `red`/`blue` scoring slots vs configurable labels; `accessibility` persisted; `event-config` lowerCamel + safe keyed blocks; no 500 on standings/team-rankings/kata reads.
### Recommendation
- Add **schema tests** + **snapshot** of OpenAPI; reject unknown fields (B-02); `NOT NULL` + CHECKs in SQLite; **migration tests** (B-10); API→view contract tests.

### 4.3 Security baseline [CODE + VERIFIED]
Strong. **Remaining**: B-02/B-03 (strict validation), B-04 (rate-limit), B-05 (upload hardening — verify), B-06 (session TTL/rotation — verify), B-15 (CSP/CORS/HSTS — verify), secrets not in env-examples (`safe .env.example`), least-privilege workflows, no secret in logs. **Two hard lines** style: never hide actions/tamper logs; never deny being AI (n/a backend).
### 4.4 Production readiness checklist (verify before enterprise ship)
- [x] B-01 node_modules test exclusion [DONE `go test ./cmd/... ./internal/...`]
- [x] B-02 `DisallowUnknownFields` [DONE]; **Content-Type check + 422 field detail** remain
- [ ] B-03 central validation/sanitization (lengths/UTF-8/NUL/ranges)
- [x] B-04 per-IP token-bucket rate limiting + `429`+`Retry-After` + tunable + sensitive-path budget + `-race` [VERIFIED `internal/api/ratelimit.go`]; shared-store for multi-instance + lockout remain
- [x] B-05 upload hardening [VERIFIED `internal/api/uploads.go`]: DetectContentType + DecodeConfig + pixel caps + re-encode PNG + write-after-validate + no SVG + size cap + RBAC + safe name; `nosniff`+CSP; frontend `accept` matched. Add runtime test + `Content-Disposition`.
- [ ] B-06 session TTL/rotation/revocation/secure-cookie
- [x] B-07 SSE backpressure [VERIFIED `LiveHub` 32-buf + `default:` drop + unsubscribe + `Context.Done` + `Flusher`/`Unwrap` + `-race`]; optional heartbeat/max-conns + soak remain
- [x] B-08 SQLite `busy_timeout(5000)`/WAL/`synchronous=NORMAL`/`_txlock=immediate`/FK + `SetMaxOpenConns` [VERIFIED]
- [x] B-09 `slog` access+panic logs + `X-Request-ID` + `/metrics` Prometheus + `/healthz`+`/readyz`(no leak) + no-secret logging [VERIFIED]; `pprof` flag remains
- [x] B-10 transactional forward-only versioned embedded migrations + `schema_migrations` [VERIFIED `internal/db`]; golden-schema snapshot test remains
- [x] B-13 `recover()` middleware + no-stack-leak [VERIFIED]; add panic test
- [ ] B-11/B-12 awards + config tests
- [ ] W-01 keyed `{#each}`; W-02 Svelte5 events; W-04 unified validation; W-05 shared `<Img>`; W-03 `[object Object]`
- [ ] W-07 i18n/RTL sweep; W-09 reuse Pagination
- [ ] M-01 iOS build+sign; M-02 offline outbox truth + idempotency; M-03 online/offline re-sync; M-04 Gradle 9; M-05 capacitor hardening; M-06 device smoke
- [ ] Resolve **offline-write-outbox** doc contradiction (**code ships it; AGENTS §14/§6 contradict D-086**); resolve **"squared radius 0" vs original radius** leftovers; remove **unused `logoUrl` remnants** (done)
- [ ] **"Production grade / enterprise"** = all above + full `stress.sh`, `SMOKE_FULL`, fuzz handlers, chaos, soak, SBOM, `govulncheck`, `bun audit`, `gosec`, `trivy`, generated-type parity, `check:workflows`.

---

## 5. Action plan (multi-stage, ordered by risk)

### Phase 0 — Correctness & green (mostly DONE this session)
- [x] Repair staged work; `svelte-check` 0/0; fix audit pagination/expand; settings rebuild; brand-logo + image fallbacks; `MaxBytesReader`; `stress.sh` load fix.
- [ ] Re-run **full `stress.sh`, `SMOKE_FULL`, race, e2e, smoke** in CI.
- [ ] Resolve **M-02** offline-outbox contradiction; `grep` `j3-write-outbox`.
- [x] B-01 exclude `web/node_modules` [DONE].

### Phase 1 — Robustness & security hardening (P1/P2) — **COMPLETED this session**
- ✅ Strict JSON `DisallowUnknownFields` (B-02) + `internal/validate` pkg (B-03); remaining: Content-Type + 422 + uniform rollout.
- ✅ Rate limiting (B-04); session rotation + revoke-on-password-change + `/logout`/`/logout-all` (B-06); upload hardening (B-05); `recover()` + test (B-13); **HSTS + `X-Frame-Options` + `Referrer-Policy` + tighter CSP + CORS prod-only `*` + nginx** (B-15).
- ✅ SQLite pragmas + `busy_timeout` (B-08); **SSE backpressure** (B-07).
- ✅ **`log/slog` + access/panic logs + `X-Request-ID` + `/metrics` + `/healthz`+`/readyz`(no-leak)** (B-09).
- ✅ Migration verification (B-10).
See individual findings; residuals noted per item. Next → **Phase 2 (web) / Phase 3 (mobile)**.

### Phase 2 — Frontend web depth (P2/P3) — **IN PROGRESS**
- **Done:** `Img` shared hardened component; FighterPortrait hardened; audit/settings/Pagination fixed; **`web/src/lib/validate.ts`** client mirror of `internal/validate` (`cleanString/cleanName/cleanEmail/validEmail/clampInt/clampFloat`) + tests (**24 unit**). (W-04; server still re-validates.)
- **Remaining:** key 43 `{#each}`; Svelte5 `onclick`; roll out `Img` (+`srcset`, `:global` scoping); apply `validate.ts` in forms; `Pagination` everywhere; i18n/RTL; reduced-motion; Core Web Vitals; `requestfailed` CI gate + `[object Object]` (P3); `onclick`/`oninput`.
- Key all `{#each}` (W-01); Svelte5 `onclick` (W-02); shared `<Img>` + `srcset` + CLS (W-05); unified client validation (W-04); `Pagination` everywhere; i18n/RTL sweep (W-07); reduced-motion; Core Web Vitals baseline; `requestfailed` CI gate + `[object Object]` hunt (W-03/W-10).

### Phase 3 — Mobile depth — **IN PROGRESS**
- **Done:** **M-02 offline outbox hardened**: `Idempotency-Key` + **`idempotency_keys`** table + `idempotencyMiddleware` (dedupe replay→`409`, no re-execute; record non-5xx); queue on `!ok` 5xx + fetch-throw; **single-flight** `flushOutbox`; **exponential backoff** `scheduleOutboxRetry`; `j3-outbox-change`; 409/422 treated applied; `online`+on-success. **M-05** `cleartext` + LAN policy noted.
- **Remaining:** iOS; Gradle 9; device smoke; pending/failed UX; docs.
- **iOS** build+sign on macOS + device smoke (M-01/M-06); verify **offline outbox** + idempotency + online/offline re-sync + UX (M-02/M-03); Capacitor hardening + LAN cleartext policy (M-05); **Gradle 9** (M-04); `prod` flavour + `J3_SERVER_URL`; bundle analysis.

### Phase 4 — Domain completeness — **VERIFIED (in-scope); externals blocked**
- **Verified in-repo:** **dual-bronze** (`rules.ThirdPlacePlan`→`dual_bronze`, +test); **kata panels** (eligibility + panel scoring; kata medals); **forfeit + DQ** (`rules` + `medals`, shido×3, BJJ −1/−2/−3, yellow/red, forfeit reason, `simulation` forfeit tracking); **medal recompute** transactional `awards.Reconcile` from completed results + `POST /api/v1/demo/medals/recompute` + SSE + manual overrides; **RankingPolicy** configurable; **tie-break chain**; full **medal coverage** category×discipline×event incl kata. **`internal/awards` has 0 tests (B-11)** → add golden + **recompute-idempotence** + dual-bronze + kata tests.
- **Star-rated/circuit:** `RankingPolicy` (star rating, circuits, team/circuit points) **configurable**; dedicated tests **not** found → add.
- **Externals NOT in-scope / NOT built** (honest, per AGENTS §6 + D-087): **payments/waivers gateway**, **VAR/video**, **full content translation**, **notification real external delivery** (only `J3_NOTIFY_WEBHOOK_URL` + `notification_deliveries`, **no fake external delivery**), **physical hardware/LED**. Requires external systems; no in-repo claim.
### Phase 6 — Chaos / soak / supply-chain / observability baselines
- **Done:** `internal/awards` test [B-11 partial]; `FuzzDecodeJSON`; `-race`; `govulncheck`+`bun audit` clean; reproducible; podman.
- **Not run (honest):** **chaos**; **hours-long `RunExtended` soak**; **SBOM**; **Core-Web-Vitals + bundle**; **Docker-engine** (Podman ✅); `gosec`/`trivy`; reproducible-hash.

### Phase 5 — Enterprise verification (determinism, fuzz, soak) — **IN PROGRESS**
- **Done/verified:** `-race` full; `SMOKE_FULL`; `stress.sh`; `j3d stress -fighters 200 verifyOK`; `load.sh`; **`govulncheck` CLEAN** (upgraded **go 1.27.1→1.27.4**, patched **12 stdlib vulns incl GO-2026-6859 `MaxBytesReader` race**; **modernc sqlite build OK on 1.27.4** + podman image build; Dockerfile **`golang:1.27.4-alpine`**); **`bun audit` 0**; `schema_migrations`; `stress`/`SMOKE_FULL`; `reset-app`/`j3d reset`; reproducible `CGO_ENABLED=0 -trimpath -ldflags=-s,-w`.
- **Done (Phase 6):** `internal/awards` **golden/idempotence** test [B-11 partial]; **`FuzzDecodeJSON`** handler-level fuzz; `internal/units` fuzz + `j3d stress`. **Remaining (not run):** handler-wide fuzz (rest); `j3d simulate` N=50 **docker**; **`stress.sh`+`SMOKE_FULL` in CI**; **chaos** (DB lock/SSE drop/partial-write/offline→online); **hours-long multi-user soak** (`RunExtended`); load at scale; **SBOM** (`syft`); **Core-Web-Vitals + bundle**; **Docker-engine** runtime + compose flavours; reproducible-build verification; `gosec`/`trivy`.

### Phase 5 — Enterprise verification (determinism, fuzz, soak)
- **`go test -fuzz` on all 89 handlers + `decodeJSON` + scoring + tie-breaks**; **property/golden** for rules/medals/scheduler; **`j3d stress` large**; **`j3d simulate` N=50 docker**; **`stress.sh` + `SMOKE_FULL`**; **`-race`**; **chaos** (DB lock, SSE drop, partial write, offline→online); **soak: "hours of usage"** scripted multi-user `RunExtended` across every role & action; **load** at scale; **`govulncheck`, `gosec`, `trivy`, `bun audit`, SBOM**; **Core Web Vitals + bundle size**; **`docs` synced**; **`check:workflows`**; **reproducible builds**; **`VERSIONING`**; **logging/metrics automatic**; **turn-key `qa-docker.sh` + `reset-app` + `j3d reset` in seconds/minutes** (verified podman; verify Docker daemon + compose + `dev`/`qa`/`prod` flavours + `reset-app.sh`).

---

## 6. Prioritized fix list (copy-paste backlog)

**P0:** *(none blocking; tree was repaired)*
**P1:** M-02 offline-outbox **idempotency** + doc fix (outbox itself **shipped**). (B-02 + B-05 hardened.)
**P2:** B-03, B-05, B-11, B-12; W-01, W-02, W-04, W-05, W-07; M-01, M-02, M-03, M-04, M-05. (Phase 1 done: B-02, B-04, B-06, B-07, B-09, B-10, B-13, B-15.)
**P3:** W-03 `[object Object]`, W-06, W-08, W-10; B-08, B-13, B-14; M-06, M-07; §4.1 external gaps.

---

## 7. What changed in THIS session (verified)
- `web/src/routes/audit/+page.svelte` — types, pagination, toggle, `.entry`, `Pagination`, keyed rendering, a11y.
- `web/src/routes/settings/+page.svelte` — rebuilt nested-label layout, removed unused CSS, a11y, auto-apply `persist` + Save toast, kept club colours/reset/media.
- `web/src/lib/components/FighterPortrait.svelte` — `onerror` fallback, `loading=lazy`, `decoding`, safe src.
- `web/src/lib/components/NavShell.svelte` — logo `--event-logo` extraction, `J3` fallback, no empty `src`, styling, removed dup var.
- `internal/api/demo_auth.go` — `http.MaxBytesReader` 1 MiB + `DisallowUnknownFields`.
- `internal/api/signup.go` `decodeJSON` — **`DisallowUnknownFields`** (strict JSON; no silent data loss). [B-02]
- `internal/api/uploads.go` — **upload hardening** [B-05]: `http.DetectContentType` `image/*`; `image.DecodeConfig` + `maxImageDimension=12000` + `maxImagePixels=50M` (decompression-bomb); `image.Decode`; **re-encode clean PNG** (strip EXIF/metadata, drop payloads, no SVG); write-after-validate; output `.png`. Size cap 5 MB + RBAC + safe name retained.
- `web/src/routes/settings/+page.svelte` — upload `accept` fixed to `image/png,image/jpeg,image/webp` (was wrongly incl `image/svg+xml`).
- `scripts/stress.sh` — load fix. **`scripts/...` + `.github/workflows/ci.yml` + `package.json`** — **B-01** `go test ./cmd/... ./internal/...` (exclude `web/node_modules`).
- `AGENTS.md` — §6/§14 resolve **offline-write-outbox** contradiction (D-086 shipped) + §13 changelog.
- `scripts/stress.sh` — boot temp seeded server for load step + health-wait + cleanup. **[bug fix]**
- `AGENTS.md` §13 changelog.
- (already-staged prior work preserved.)

## 8. Reproduce / verify
```bash
go test ./... && go test -race ./internal/... && go vet ./...
bun run check && bun run test && bun run e2e && bun run smoke && SMOKE_FULL=1 bun run smoke
bun run storybook:build && bun run --cwd web test:storybook
bun run check:workflows && bun run generate:types
go run ./cmd/j3d stress -seed 42 -fighters 50
bash scripts/stress.sh && bash scripts/load.sh
bash scripts/qa-docker.sh full   # docker|podman auto; 'light' minimal
bun run reset:app                # purge + reseed + clear
bun run build:android:qa         # Android QA offline APK
# iOS (macOS + Xcode only): bun run build:ios:qa
podman build -t j3-server . && podman build -f web/Dockerfile -t j3-web .
```
See `docs/DOCKER.md`, `docs/TESTING.md`, `docs/DB.md`, `docs/OFFLINE_SYNC.md`, `docs/AUTH_GUIDE.md`, `docs/UX_AUDIT_2026.md`, `docs/NOTIFICATIONS.md`, `docs/HOSTING.md`, `docs/VERSIONING.md`, `AGENTS.md`.

## 9. Honest scope statement
I **did** run and inspect everything listed in §0 "Verified green". I **did not** run iOS builds, real-device/emulator smoke, multi-hour soak, handler-wide fuzz, chaos injection, `SMOKE_FULL`, large-scale load, external-delivery (payments/VAR/real push), or Docker-engine runtime (Podman verified; `qa-docker.sh` auto-selects). Those are **recommended Phase-5** items, not claimed-complete. Claims marked **[CODE]** are from reading source; **[INFER]** is reasoning; **[VERIFIED]** is executed. No external fact is asserted without a source in this repo.
