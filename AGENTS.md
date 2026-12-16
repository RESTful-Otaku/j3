# J3 (J Cubed) — Agents & Project Brief

> **Living document** — read this first, keep it current, and update §§11–14 when work lands.
> Keep it short: detail belongs in `docs/`, `docs/API.md` and git history.

| Field | Value |
|---|---|
| Status | Delivered: branded offline-capable venue platform, full auth/invite chain, officials console, mid-event Okami 2027 seed, app-wide Live/Sim replay, immediate real-time view updates, full per-discipline medals, containerised QA stack, phone-scoped UX, QA mobile builds, PolyForm NC licence, free hosting plan. Hosted CI/Release/Deploy green and `v0.7.5` published (2026-11-24); local gates green. Repo is public and hosted CI runs on free public runners. |
| Repo | `git@github.com:RESTful-Otaku/j3.git` (`main`) |
| Working dir | `/var/home/restful-otaku/Dev/projects/j3` |
| Created / updated | 2026-11-19 / 2026-11-24 |

---

## 0. How to use this file

1. Read §§1–3 before changing code.
2. Check §§11–12 before choosing an approach.
3. Update this file when you settle a decision, finish a roadmap item or complete a session.
4. Prefer small reversible decisions recorded here over silent assumptions.
5. Domain truth beats convenience: model configurable federation rules as config, never constants.

## 1. Mission

J3 is a **white-label platform for creating and running any Japanese Jiu Jitsu event** — one
configurable engine, any organiser/ruleset/discipline/format/display, online or with no venue
internet. Users: organisers, clubs, fighters, officials, spectators.

Core promise: *one configurable engine, every Jiu Jitsu event, fully branded, offline-capable.*

## 2. Non-negotiable principles

1. **Everything is data-driven** — rules, formats, branding, roles and layouts are versioned config.
2. **Offline-first** — local scoring reconciles deterministically; one SQLite file is a backup.
3. **Deterministic, auditable engine** — same config + events = same results; every write has actor,
   timestamp and undo/correction trail.
4. **Multi-mat/multi-display first-class**; every view has its own URL and stays live-synced.
5. **Accessible by default** — W/L/D use colour *and* glyph; phone → LED wall layouts.
6. **Local-first, cloud-optional** — venue LAN box authoritative; cloud publish later.
7. **One source of truth for types** — generated TS from OpenAPI/Go.
8. **Small vertical slices**, demoable early; QA feedback loops outrank breadth.
9. **Usable by non-technical people** — guided wizards, defaults, validation, progressive
   disclosure; raw config is an opt-in escape hatch only.
10. **Runnable full demo is a deliverable** — `bun run dev` boots the whole app with realistic seed.
11. **Automate the heavy lifting** — eligibility, pools, seeding, schedules and promotions from
   organiser constraints, with controlled randomisation and same-club spread.
12. **Final quality bar** — no bad states; polished, animated, dependable, thoroughly tested.

## 3. Config model

| Layer | Controls |
|---|---|
| Tenant / Organisation | branding, isolation, plan gates, locale |
| Theme | logo, banner, colours, fonts, display layouts |
| RuleSet | points, penalties, timers, rounds, golden score, DQ thresholds |
| CategoryScheme | age/weight/height/belt/gender ranges and policies |
| FormatPolicy | format by entrant count, seeding, BYEs, separation, bronze |
| Discipline | Fighting, Ne-Waza, Randori, Kata, drills, sparring… |
| RankingPolicy | medal/team points, circuits, star rating |
| RolePermissions | authority matrix for create/invite/score/override/publish |

Config is **immutable per event** (snapshot at start); new events get new snapshots.

## 4. Domain entities (short form)

`Tenant → Theme, Users, Clubs, Events`. `Event → Disciplines/Categories/Entrants`,
`RuleSet+FormatPolicy+CategoryScheme snapshot`, `Mats`, `Brackets/Stages/Slots/Fights`,
`FightEvents`, `KataPerformances/PanelScores`, `Schedule/Callouts`, `Rankings/Medals`,
`Announcements`. Supporting: invites, registrations, check-in, weigh-in, assignments, audit,
incidents, notifications, media, exports.

## 5. Domain rules (research inputs — configure, don’t hard-code)

- **Disciplines**: JJ Fighting System (strike/throw/ground, perfect = Ippon), Ne-Waza/Katamewaza,
  Tachi-Waza/Randori, continuous fighting, Kata (individual/pair/team/bunkai), training/sparring.
- **People**: age policy (calendar-year or event-day), weight (Gi/No-Gi, male/female/youth,
  metric stored canonical), height, belt/rank (full JJJ spectrum + custom ranks), optional gender,
  match-length by age/belt/Gi, weigh-in tolerance/re-weigh/out-of-class flags.
- **Formats**: 1 no contest, 2 best-of-3, 3–5 round robin, 4 single elim + bronze, 6 pools of 3,
  7+ double elim/repechage, true-double vs consolation-double explicit; BYEs, separation,
  two-match guarantee, configurable 3rd place.
- **Scoring**: Ippon/Waza-ari/Shido, BJJ points, Fighting System points, holds (10/15/20s),
  submission/tap instant win, best-of-N, golden score, kata panel 5.0–10.0 with high/low drop.
- **Penalties**: shido×3 = DQ, BJJ −1/−2/−3, yellow/red ladder, forfeit with recorded reason.
- **Tie-breakers**: ordered chain (wins → subs → points → head-to-head → conceded → fastest …).
- **Rankings**: medal points, win bonuses, club totals, star-rated events, seasons/circuits.
- **Scheduling**: rest intervals, multi-day/multi-mat, conflicts, drift, on-deck, callouts.

## 6. Feature map (delivered unless noted)

- **Setup**: five-step persisted wizard, templates at every level, clubs/fighters imported from
  templates, rule snapshots, validation with jump-to-section, capacity + voluntary move-up.
- **People/auth**: see §7. Fighter profile with photo, club logo, stats and belt.
- **Registration**: fighter/spectator self-signup, compatible-category offer, club affiliation or
  independent, guardian consent for minors, check-in/weigh-in, QR badges.
- **Formats**: pools, BYEs, seeding, club/country spread, round robin, single/double elim,
  repechage, dual bronze or third-place rematch only if not already met, drag/drop override with
  per-round history.
- **Live scoring**: authoritative server clock, hold/submission/penalty events, undo, assignment
  checks, result locking, SSE fan-out, officials console with 400-entry JJJ catalogue and
  server-resolved points. Material writes also emit cheap `state.changed` invalidations, so brackets,
  officials, scoreboard/mat/display, public, tables, pools, overlay, widgets and ceremonies refetch
  immediately in live mode while replay mode stays isolated.
- **Medals**: deterministic podiums per category × discipline × event type (fighting, Ne-Waza,
  Randori, continuous/sparring, kata/weapons), dual-bronze policy, manual overrides and one-shot
  recompute from completed results via `POST /api/v1/demo/medals/recompute`.
- **Kata/drills**: catalogue, numbered rounds, bunkai, panel judging, advancement, weapon kata,
  fair sparring rotation.
- **Displays**: `/display`, `/public`, `/brackets`, `/tables`, `/pools`, `/control`, `/setup`,
  `/data`, `/audit`, `/settings`, `/details`, `/simulate`, `/official`, `/mat`, `/ceremony`,
  `/view`, `/ui`; PA/TTS toasts, celebrations, Street Fighter default with contrast-safe bright fills,
  ultrawide CSS; resizable nav with themed active state; full-bleed host banners; explicit
  **Live event / Simulated tournament** nav toggle. Sim mode shows a global replay widget on every
  view (play/pause, restart, step, scrub, ¼×–8× speed, live/table/bracket/ceremony state); `/simulate`
  is the full event-by-event console. Fighter corners default to **Red vs White** and are fully
  configurable per event; internal scoring slots stay `red`/`blue` for deterministic results.
- **Builder**: drag/resize/save/clone/load/delete live widget layouts; standalone `/view` screens.
- **Data**: generic allow-listed query API, data explorer, audit view, CSV import/export, uploads
  with dominant/highlight colour extraction, 11-locale label dictionary.
- **Scheduling**: persisted timeline, drift, projections, mark-complete, rest warnings, big clock.
- **CLI/mobile**: TUI `dev.sh` with Docker QA submenu, Capacitor Android/iOS, self-contained branded
  QA APK with bundled seeded SQLite and read-only API snapshot plus offline simulated writes; live LAN
  data when reachable. Phone UI uses safe-area-aware chrome and compact fight/match cards.
- **Local QA stack**: Docker/Podman images, one-shot seed/sim containers, shared SQLite volume, nginx
  same-origin `/api` proxy (SSE-safe), `full`/`okami`/`clean`/`light`/`dev` modes and `j3d simulate`.
  Simulated fights use catalogue point values (typical totals 10–40) and instant-win submissions.
- **Not yet wired (external dependency)**: payments/waivers, VAR, full content translation,
  physical-device install, venue hardware tuning. (Offline read-cache + **write outbox** `j3-write-outbox`
  shipped, D-086; idempotency-key hardening recommended — `docs/PRODUCTION_AUDIT.md`.)

## 7. Auth & authority chain

- Roles: **admin → runner → official/moderator → club leader → participant**; `admin` is stored as
  `tournament_runner` + `is_admin=1` but exposed as `admin` everywhere.
- Hosted owner bootstraps from `J3_OWNER_EMAIL`/`J3_OWNER_NAME` (defaults `j3@local` / `J3 Owner`).
  `J3_OWNER_PASSWORD` wins; otherwise a strong one-time password is logged and first login forces a
  change via `POST /api/v1/auth/password`.
- Public signup creates only **fighter/spectator**. All privileged accounts arrive through hashed
  token invites with `/invite/<token>` URLs; create/accept/revoke are audited. Club leaders are
  scoped to their own club; password reset never activates a pending invite.
- Demo: `GET /api/v1/demo/credentials` (password `demo`) backs login sheet, `/demo-accounts` and
  one-click identity switching that mints a real server session. Offline APK bundles the sheet so
  phones can switch identities without LAN; privileged writes still need the venue server.
- RBAC controls visibility and capability; per-contest assignment required to score (admin/runner
  override). Every material action is auditable. Details: `docs/AUTH_GUIDE.md`.

## 8. Architecture & platforms

- Go single binary + pure-Go SQLite (`modernc.org/sqlite`), REST + SSE, OpenAPI contract.
- SvelteKit + TypeScript + Bun (never npm); generated `web/src/lib/api-types.d.ts`.
- Venue server authoritative; devices use local replica/outbox for reads; client sends
  `techniqueId`/`pointLabel`, server resolves points. A single SQLite file is portable backup.
- Pure Go algorithm packages: eligibility, pools, seeding, brackets, promotion, scoring resolver,
  tie-breaks, scheduler — golden/property/simulation tested.
- Responsive 6" phone → LED wall; phones (`<=700px`) show only public/participant screens;
  operator tools stay on tablet/desktop/projector. Capacitor iOS/Android, PWA.

## 9. Roadmap

| Phase | Status | Scope |
|---|---|---|
| 0 Foundation | ✅ | Go API/SQLite, SvelteKit shell, generated types, seed, QA dashboard |
| 1a Sign-up/pools | ✅ | units, stats, compatibility, constrained pools |
| 1b Displays/CLI | ✅ | URL boards, ultrawide, PA, toasts, TUI, Capacitor |
| 1c Setup/data | ✅ | wizard, query API, audit, settings, capacity rules |
| 1 Setup completeness | ✅ | templates, rule snapshots, medals end-to-end |
| 2 Formats/rules | ✅ | stages/slots, BYEs, tie-breaks, dual bronze |
| 3 Live scoring | ✅ | server timers, SSE, holds, penalties, undo, multi-mat |
| 4 Displays/scheduling | ✅ | boards, drift, TTS, builder, overlays |
| 5 Kata/drills | ✅ | catalogue, panels, advancement, rotation |
| 6 White-label depth | ~ | check-in/weigh-in, team points, CSV, overlays, 11 locales; external gaps remain |
| 7 Verification | ✅ | fuzz/property/sim, 118 E2E, smoke, load, race, QA |

## 10. Definition of done

Deterministic golden/property tests; 401 boundary and route-parity tests; Playwright + axe on all
routes; smoke + load + race + build + generated-type parity green; docs synced; no known bad
states. Offline read-cache + `j3-write-outbox` shipped (D-086); idempotency-key hardening recommended (`docs/PRODUCTION_AUDIT.md`).

## 11. Decision log (compressed)

| ID | Decision |
|---|---|
| D-001–D-009 | Living AGENTS doc; versioned config snapshots; venue server authoritative; pure-Go SQLite; generic rulesets + full rank data; RBAC invite hierarchy; venue-only v1; git atomic commits; Phase 0 start. |
| D-010–D-019 | Zero-tech setup fundamental; Bun; runnable seeded demo; ~60 demo accounts; self-signup with stats; automated constrained pools; light/dark; approval for privileged role requests (superseded by D-052); strict + consent category compatibility. |
| D-020–D-035 | Dedicated URL boards; dashboard templates; toasts/undo; auto bracket; local uploads; audit view; allow-listed query API; polish + production verification mandatory; capacity/disruption rules; rank/safety presentation; 11 locales; pointer-drag builder; server-resolved points; capability-scoped uploads. |
| D-036–D-048 | Direct pointer manipulation in builder; full catalogue; technical outcomes reuse fight vocabulary; Okami 2027 mid-event seed; branded LAN-baked APK; phones are participant screens; APK bundles SQLite + read-only snapshot. |
| D-049–D-053 | Owner `j3@local` / `J3 Owner` overridable; env password or one-time generated + forced change; `admin` virtual role without role CHECK migration; privileged accounts only via token invites; demo credentials/identity switching work offline. |
| D-054–D-058 | CI mobile builds produce installable Android QA APK, iOS simulator app and signed real-device IPA when Apple secrets exist; emulator/simulator runtime smoke is required; QA builds self-seed and auto-login as admin; white-label title comes from event config; PolyForm Noncommercial 1.0.0 with attribution; Oracle Always Free A1 recommended for free prod/staging. |
| D-059–D-063 | One shared theme store; pure-white light, high-contrast dark gray and loud Street Fighter themes; organiser title/logo/banner/primary/secondary overrides applied from event tokens with computed readable ink; safe `.env.example` plus least-privilege workflows; `v*` tags publish versioned hosted APK/`.app` built with public `J3_SERVER_URL`, with signing secrets optional rather than release-blocking. |
| D-064–D-068 | GitHub releases publish only source, Linux server binary, versioned APK and iOS simulator `.app.zip`; Street Fighter is the default theme and dark ink keeps its neon gradient readable; nav is drag-resizable with a strong active border and banners use `contain`; demo replay is a shared global playhead with pause/restart/scrub and derived Mat/Table/Bracket/Ceremony state; standings/team rankings/kata reads are event-scoped and public-safe so tables never 500. |
| D-069–D-074 | Global Live/Simulated nav toggle with URL/localStorage persistence and a replay widget on every view; full event-by-event `/simulate` console; containerised Docker/Podman QA stack with static web proxy, one-shot seed/sim jobs and `j3d simulate`; `golang` pinned (1.27.4-alpine; patched stdlib vulns; verified modernc build + `govulncheck` clean); SSE `state.changed` invalidations for every operational view; deterministic full medal set per category/discipline/event type including kata, with manual overrides and recompute. |
| D-075 | Hosted CI is free-only: every job in every workflow is gated to public-repo visibility and `check:workflows` enforces it, so the private repo never requests a paid or 10× runner; local QA auto-detects a *working* Docker/Podman daemon and falls back to free host ports. |
| D-076 | Seeded events default to Red vs White corner labels/colours applied across mat, official, details, brackets, overlay and replay; stable `red`/`blue` scoring slots keep audit deterministic. |
| D-077 | Hosted Android smoke waits for adb `sys.boot_completed` and the package manager, retries APK installs, launches via `am start` with a monkey fallback, tolerates `pidof` misses under `pipefail`, and treats `uiautomator` dumps as diagnostics while gating on screenshot/logcat. |
| D-078 | Hosted release APK builds generate the standard Android debug keystore when no signing secrets are configured, so free public runners can still publish an installable signed APK. |
| D-079 | Android smoke uninstalls any prior signed build before install and scopes crash detection to the app PID/package, so QA/release key swaps and unrelated system warnings do not fail hosted deploys. |
| D-080 | Local builds stage into root `build/{android,ios,web,server}`; mobile outputs include the seeded SQLite/API snapshot, iOS stages synced assets plus an Xcode-built `.app` when available, and `release.sh` mirrors web/server outputs into `dist/` for existing deploy commands. |
| D-081 | Local QA APK is self-contained: bundled seeded SQLite and read-only API snapshot, offline fallback for Capacitor's HTTP 200 HTML responses, simulated writes persisted in `localStorage`, QA autologin and full-phone route unlock; hosted/production phones keep participant-only scope. |
| D-082 | Phone UI is purpose-built: safe-area tokens on fixed chrome and overlays, compact duel/match/score cards, horizontally scrolling contest tabs, touch promotion controls on their own bracket line, and 320px/safe-area E2E guards. |
| D-083 | Explicit local `dev`/`qa`/`prod` web flavours stage into `build/web-{dev,qa,prod}` with configurable API URLs; production is mirrored into `build/web` and `dist/web` so existing deploy commands are unchanged. |
| D-084 | The same three flavours cover mobile: `dev` targets the local venue server, `qa` is standalone/seeded with autologin and full-phone QA routes, and `prod` requires `J3_SERVER_URL` with participant-only phone scope. Android stages `j3-{dev,qa,prod}.apk` (QA also as `j3-demo.apk`); iOS stages matching asset sets. |

| D-085 | DB clean/purge/reseed/rebuild `scripts/db.sh` + `j3d reset/seed`; extended deterministic multi-user `j3d stress`/`RunExtended`; `scripts/stress.sh` gauntlet; Svelte `/ui` + `component-gallery.spec.ts` Storybook-equivalent; `Pagination`; pared-down `dev-lite`. |
| D-086 | Offline reliable web+mobile: last-known-good read cache (not masking auth), `j3-write-outbox` replay on `online`, QA offline snapshot + offline writes; server authoritative; no secrets cached. |
| D-087 | Notifications fan-out `notification_deliveries` (push/email/sms; all user types; kinds; `J3_NOTIFY_WEBHOOK_URL`; `notifySuccess(...,undo)`; `ConfirmDialog`); no fake external delivery. |

Rationale and status for older decisions remain in git history; all listed decisions are accepted.


| D-088 | Storybook 10 for SvelteKit (`@storybook/sveltekit`, addon-svelte-csf/a11y/docs/vitest) + J3 stories; `storybook`, `storybook:build`, `component:qa`, `test:storybook`; unit vs storybook Vitest projects. |

## 12. Open questions

1. True double vs consolation double as default? (configurable either way)
2. Target locales beyond EN/JA? (11 label locales shipped)
3. Preferred Go→TS generation? (OpenAPI codegen shipped)
4. Minimum LED/projector aspect ratios?
5. Existing brand assets/domain? (J3 logo/banner integrated)
6. Final first-migration table set? (core entities agreed)
7. Role requests vs invite-only? (invite-only chosen, D-052)
8. Exact compatibility chains per federation? (configurable ranges + consent)

## 13. Change log (recent)

- **2026-12-16 — Final bug hunt & CI fix**: contest result locking (officials cannot mutate a finished contest; organisers can still correct), undo reverts hold/technical state, every list/audit default resolves the active event, the anonymous fight feed hides height/weight, shutdown cancels SSE streams, people imports reuse clubs and resolve belt labels, kata advancement is duplicate-safe and keeps category context, catalogue `techniqueId` is authoritative (unknown ids are 400), manual medal overrides suppress the derived podium, docs markdown keeps code spans and empty table cells intact, all live views share one SSE stream, Settings is one tap away on phones, responsive builder/settings/TUI, and the CI load gate disables the abuse limiter (it was measuring 429s).
- **2026-12-16 — Production hardening & visual pass**: production login no longer dead-ends on an undeliverable MFA code (`J3_MFA=off|demo|required`, direct session by default outside demo); public templates endpoint locked down; per-category pool regeneration; runner can no longer manage admins; standings no longer multiply wins by entrant rows and count DQ results; query API honours table RBAC; official assignment is organiser-only; technical DQ records the loser (`dq_<loser>`); bracket double-promotion guarded; idempotency keys reserved atomically before executing; SSE connection cap; HTTP timeouts/CORS/JSON errors/404s tightened; event-details data now seeded for `ev-demo` and projected from the setup wizard (venue, required equipment, disciplines, formats); `/event` page rebuilt with empty states and real announcements; Small/Medium/Large (`local`/`regional`/`international`) tournament seeds (`j3d reset -scale`, `J3_SEED_SCALE`) and matching `simulate`/`stress` scales; accessibility modes now actually apply (font scale, contrast, monochrome, dyslexic, reduced motion, density, versus layout, card defaults, photo/logo toggles); mobile public board sections visible again, drawer is a modal with focus trap, safe areas corrected; sign-out added; overlay is chromeless/transparent; service worker stops caching SSE/private API responses; audit pagination, weigh-in validation, live-poll overlap, media URL rewriting, club/portrait imagery scaling and many smaller UI fixes; password-reset tokens are claimed atomically and revoke sessions; announcement fan-out is queued off-request; the public fight feed is event-scoped; the service worker caches only public event data and no longer requests `[object Object]`.
- **2026-11-29 — Phase 1 hardening**: `internal/validate` pkg (trim/NUL/UTF-8/length/email/clamps/slug) + applied in signup; `decodeJSON`+`demo_auth` `DisallowUnknownFields` + 1 MiB; **uploads** (`DetectContentType`, `DecodeConfig` + `maxImageDimension=12000` + `maxImagePixels=50M`, re-encode clean PNG, write-after-validate, no SVG, `Content-Type`-fix; frontend `accept`); `internal/api/ratelimit.go` per-IP token bucket + `429` + sensitive-path budget + `J3_RATE_LIMIT*` + `-race`; **session** `POST /api/v1/auth/refresh` rotation + revoke-on-password-change + `/logout` + `/logout-all`; **security headers** `X-Frame-Options:DENY` + `Referrer-Policy:no-referrer` + **HSTS** + tighter CSP + CORS `*` demo-only + nginx; **`log/slog` access+panic + `X-Request-ID` + `/metrics`** + `/readyz` no-leak + `recover()`; SSE backpressure verified + `http.Flusher` preserved; migrations verified; OpenAPI+type parity. See `docs/PRODUCTION_AUDIT.md`. All gates green.

- **2026-11-29 — Deep sanity & polish pass**: repaired in-progress staged work that broke `svelte-check` (audit `expandedId` type, broken `Pagination` import, incomplete audit-page restructure; settings page restored nested-label layout matching CSS + removed unused selectors + a11y label/control association); fixed audit pagination (`$: page = 1` reset bug → `clampPage`, working page-size, expand toggle); restored audit `.entry` + Before/After expansion; restored brand-logo `J3` fallback + `onerror` fallback and `loading=lazy` on portraits + fighter-image error swap; `FighterPortrait` failed-image handling; settings auto-apply on `change` with silent persist + explicit Save toast; `http.MaxBytesReader` on remaining unbounded JSON body (`demo_auth`). All gates green: `go test`, `go vet`, `svelte-check` 0/0, 21 unit, 28 storybook, 124 E2E, smoke 81, workflows, storybook build, web+server+podman image builds, QA Docker/Podman `light` stack end-to-end.

- **2026-11-28 — UI polish & QA pass**: squared-off cards/buttons/containers (radius 0) across web+mobile; full-width event banner (`1670:544` aspect-ratio) on public board; fighter cards with photo top, club logo below, name; versus cards (Event/Category/Mat, SCORE vs SCORE Fighter, club logo + name, expanded stats); mat timer bigger (`clamp(3rem,12vw,5rem)`); brackets scrollable horizontally + vertically with horizontal/vertical toggle; movement arrow on table rows; tables/standings with club logo; settings auto-apply on change + language selector in top header; accessibility modes (font scale, contrast, monochrome, dyslexic, reduced motion, density, versus layout) persisted; admin mass-select + delete users + pagination; toasts opaque/top/dismissible/cooldown; admin delete user with confirmation. `build-android:qa` self-seeded QA APK `0.8.0`/build `8002`.

- **2026-11-27 — /event + Storybook**: event-config JSON lowerCamel + safe keyed blocks; no 500/each_key; installed Svelte Storybook + J3 stories; `docs/STORYBOOK.md`. event-config JSON lowerCamel + safe keyed blocks; no 500/each_key; installed Svelte Storybook + J3 stories; `docs/STORYBOOK.md`.

- **2026-11-27 — QA/polish gauntlet**: DB clean/purge/reseed/rebuild; extended deterministic multi-user simulation + `scripts/stress.sh`; Svelte component QA; pagination; `dev-lite`; offline read-cache + **write outbox**; notification fan-out; docs `DB/OFFLINE_SYNC/NOTIFICATIONS/TESTING/AGENT_WORKFLOW`.

- **2026-11-25 — Mobile minimal redesign (mobile-first overhaul)**: stripped back the phone UI for fighters, participants and club leaders. Removed the old-fashioned bottom tab bar — everything now lives in the collapsible hamburger drawer (top bar keeps J3 home mark + event title + hamburger). Reworked mobile cards, spacing, typography, buttons and forms for generous whitespace and larger touch targets (44px+), scoped to `<=700px` so tablets/desktops/LED are unchanged. Added a reusable animated `Card` component with expand/collapse on tap so informational containers stay compact until detail is wanted, plus view-slide and staggered-reveal animations. `/settings`, `/signup`, `/club` and `/public` are clean single-column or card-stack views. 9/9 mobile+nav E2E pass (drawer open/close/navigate, safe-area chrome, 320px name wrap, viewport fit, operator-screen gating). Card expand/collapse verified on-device via CDP.
- **2026-11-25 — Uniform build flavours**: web and mobile now share `dev` (local venue server),
  `qa` (standalone seeded data, autologin, full-phone unlock) and `prod` (requires `J3_SERVER_URL`,
  participant-only scope). Web stages `build/web-{dev,qa,prod}`; Android stages
  `build/android/j3-{dev,qa,prod}.apk`; iOS stages matching asset sets. Hosted workflows keep the
  same production/QA split and free-only gates.
- **2026-11-24 — Self-contained QA APK + mobile polish**: local QA APKs carry the seeded SQLite and
  API snapshot, survive Capacitor's HTML fallback for unknown `/api` paths and keep simulated writes
  in `localStorage`, so emulator and device QA need no venue server. Phone layouts now use safe-area
  tokens for fixed bars/drawers/toasts/dialogs/replay/guide, compact duel and match cards, a cleaner
  two-row mat score console, horizontally scrolling contest lists and bracket controls that stop
  stealing name width; 320px and safe-area E2E checks guard the result.
- **2026-11-24 — Explicit web flavours**: `bun run build:dev`, `build:qa` and `build:prod` stage
  separate bundles in `build/web-{dev,qa,prod}`; optional `J3_DEV_API_URL`, `J3_QA_API_URL` and
  `J3_PROD_API_URL` select a remote API and production still mirrors `build/web` and `dist/web`.
- **2026-11-24 — Local build outputs**: all local builds now stage into a root `build/` tree with
  `android/`, `ios/`, `web/` and `server/` directories. The Android helper copies the APK beside its
  bundled seeded SQLite and API snapshot, the iOS helper stages the same data plus the synced
  Capacitor project and a simulator `.app` when Xcode is present, and `bun run build` refreshes
  `build/web`. `scripts/release.sh` keeps `dist/` as a deploy-compatible mirror.
- **2026-11-24 — `v0.7.5` published**: free-only public-repo gates across all workflows, resilient
  Android smoke (boot wait, explicit launch, prior-build uninstall, app-scoped crash gate), debug-key
  fallback for hosted release APKs and Red vs White corners. Curated assets published from
  `569934c`; no billing or branch protection enabled.
- **2026-11-24 — Resilient Android smoke**: emulator readiness now polls adb `sys.boot_completed`,
  the smoke script waits for the package manager, disables QA side-load verification, retries
  installs, launches via `am start` with a monkey fallback, tolerates `pidof` misses under `pipefail`,
  and keeps `uiautomator` dumps as diagnostics while gating on screenshot/logcat, so hosted failures
  are actionable. Hosted release builds generate the standard debug keystore when signing secrets are
  absent, keeping free public runners able to publish an installable APK. Smoke now uninstalls prior
  signed builds and scopes crash checks to the app PID/package, avoiding key-swap and system-log
  false positives.
- **2026-11-24 — Red/White fighter corners**: seeded demo and Okami events now default to Red vs
  White corner labels and colours. Event config drives mat, official, details, brackets, overlay and
  replay surfaces while stable `red`/`blue` audit slots remain deterministic.
- **2026-11-23 — Free-only CI + resilient local QA**: every hosted job now checks repository
  visibility and `check:workflows` enforces it, so a private repo skips all runners (including the
  10× macOS job) while the now-public repo runs free; `qa-docker.sh` picks a working Docker/Podman
  daemon, falls back from busy default ports and reports the real published ports from `status`/`url`.
  Docs and release policy unchanged.
- **2026-11-23 — Live/sim modes, real-time views and full medals**: explicit Live event / Simulated
  tournament nav toggle with a persistent replay widget on every view and a full event-by-event
  console; containerised Docker/Podman QA stack with seeded/simulated modes and `j3d simulate`;
  server `state.changed` SSE invalidations make brackets, officials, scoreboards, public, tables,
  pools, overlay, custom widgets and ceremonies update immediately; medals now cover every category,
  discipline and event type including kata, with deterministic recompute and manual overrides.
- **2026-11-23 — Demo replay + display polish**: Street Fighter is the default theme with dark ink on bright fills; nav is drag-resizable with a clear themed active indicator and clipped account switcher; banners show the whole image; global demo replay supports play/pause/restart/step/scrub and follows every screen; `/public`, `/tables` and `/ceremony` render replay state; tables/kata/team rankings reads hardened against 500s.
- **2026-11-22 — Themes + versioned mobile releases**: pure-white light, high-contrast dark gray and Street Fighter themes; shared theme persistence; event token overrides for title/logo/banner/main/secondary colours with contrast-safe text; safe `.env.example` and environment/secrets guide; workflows fixed for Android SDK PATH/boot and iOS simulator parsing; tagged releases publish hosted APK/`.app` with backend URL baked in.
- **2026-11-22 — CI/CD + licensing**: mobile workflows build installable QA apps, run emulator/simulator smoke, release production server/web/API/docs/mobile artifacts; QA builds self-seed and auto-login as admin; event-config title replaces `J Cubed`; PolyForm NC licence and free Oracle hosting plan documented; TUI has one-step build+deploy actions and hosted-APK build.
- **2026-11-22 — Auth rollout**: real admin role, hosted owner bootstrap, authority matrix, token
  invites, demo credential sheet with real/offline identity switching, invite acceptance page, docs
  and full gate/CI/APK verification.
- **2026-11-22 — Phone/APK/QA**: phone-scoped routes, branded launcher assets, seeded offline APK,
  live/offline emulator evidence, E2E/smoke hardening.
- **2026-11-22 — Auth hardening**: live status/role checks, forced password change enforcement,
  admin-only matrix edits, audited invites, usable wizard invites, immediate-write SQLite lock mode.
- **2026-11-22 — Docs compaction**: AGENTS and `docs/*.md` reduced to concise living references.
- Older entries: see git history (`git log --oneline`).

## 14. Current state

**Delivered**: complete app described above; local gates green; APK verified on `j3-pixel-10-pro`
with live and offline evidence in `docs/qa/`. `v0.7.5` (`569934c`) publishes source archives,
`j3-server-linux-amd64`, `j3-android-0.7.5.apk` and `j3-ios-0.7.5.app.zip`; QA apps are built and
smoke-tested when hosted CI runs (public repo) but not published. See `docs/HOSTING.md` for free
Oracle Always Free hosting.

**Local QA builds (2026-11-25)**: `dev`/`qa`/`prod` web bundles are staged under
`build/web-{dev,qa,prod}` and production under `build/web` + `dist/web`; local and cross-platform
server binaries are in `build/server`. Android stages `j3-dev.apk` (local venue server),
`j3-qa.apk` (also `j3-demo.apk`) and `j3-prod.apk` when `J3_SERVER_URL` is supplied. Local gates are
green (`go test`, 21 web unit tests, svelte-check with no warnings, 120 E2E, `check:workflows`). The
self-contained QA APK is `build/android/j3-demo.apk` (sha256
`c8d3f6bd816e0c5e5cf2c6038351476695293c0ed187112311804079d812d620`); smoke passed on
`emulator-5554` (pid `4732`) with seeded data, no venue-server errors, zero horizontal overflow
across public/operator screens and a persisted offline `RED +1` write. Fresh screenshots are in
`build/android/smoke/screens/`. The physical Pixel was not attached, so device install remains to be
done by the user.

**Hosted CI status**: `RESTful-Otaku/j3` is public, so GitHub-hosted runners are free and the
visibility-gated workflows run normally. Final `v0.7.5` verification on `569934c` is green: CI
`45403247450`, Mobile `45403247408`, Release `45403287849` and Deploy `45403287727`. Earlier
`v0.7.5` attempts were superseded before publication (missing runner debug keystore) or fixed after
a system-log false positive; the old `v0.7.4` runs (`45099245577`, `45099245595`, `45099247549`,
`45099247622`) failed before jobs started when the repo was private. Every hosted job still checks
public visibility and `check:workflows` enforces it, so no paid or 10× runner can be requested if
visibility changes again. No billing action is needed.

**External-dependency remainder**: payment/waiver gateways, VAR/video integration, full content
translation, physical-device install, venue projector/LED tuning. (Offline read-cache + write outbox
shipped, D-086; idempotency-key hardening recommended — `docs/PRODUCTION_AUDIT.md`.)

**Next actions**: attach the Pixel and run `adb install -r build/android/j3-demo.apk`; the APK is
fully offline-seeded, so no venue server is needed. Do not enable billing or branch protection.
Local builds stage under `build/{android,ios,web,server}`; the APK's SQLite/snapshot sit beside it.
Local fast QA is `bash scripts/qa-docker.sh full` (working Docker/Podman daemon, free auto-selected
ports; see `docs/DOCKER.md`); native QA is `bun run dev`. Rebuild with `bash scripts/mobile.sh build`,
or bake a LAN/HTTPS URL with `J3_SERVER_URL="$(bash scripts/mobile.sh url)" bash scripts/mobile.sh build`.
Hosted workflows were unchanged by the local polish and remain visibility-gated/free-only.

---

_End of compact living document. Agents: keep it this way._
