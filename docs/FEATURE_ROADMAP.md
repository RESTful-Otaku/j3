# J3 Feature Roadmap & Creative Pass

**Date:** 2026-12-16 · Companion to `AGENTS.md`, `docs/PRODUCTION_AUDIT.md` and
`docs/ARCHITECTURE_AND_DEPLOYMENT_PLAN.md`.

This is a product-level pass, not a bug list. It ranks ideas by how much they
improve a real event day for organisers, officials, fighters and spectators,
and it says which ones are already implemented. Nothing here claims work that
was not built.

---

## 1. Implemented in the 2026-12-16 pass

| Feature | Where | Why it matters |
|---|---|---|
| **Next-best-actions command rail** | home dashboard | Turns the dashboard from a data dump into a run-the-event prompt: live contests, waiting queue, pools to build, medals to reconcile, access requests. Every item deep-links to the screen that resolves it. |
| **Scale-aware demo seeding** (`small`/`medium`/`large` = local/regional/international) | `j3d reset -scale`, `J3_SEED_SCALE`, `simulate`/`stress -scale` | Lets anyone demo and load-test a club night or an international open in one flag; test data now spans 12 → 160 fighters, 2 → 8 clubs, 2 → 8 mats. |
| **Event-details projection** | setup wizard → `event_info`, `kit_requirements`, `discipline_rules`, `discipline_formats` | Venue and required equipment entered at creation now actually appear on the event page instead of vanishing into one JSON blob. |
| **Working accessibility modes** | `[data-*]` CSS + portrait/logo/versus/card consumers | Font scale, high contrast, monochrome, dyslexic spacing, reduced motion, density, versus layout, card defaults and photo/logo toggles now change what is rendered instead of only being stored. |
| **Chrome-less broadcast overlay** | `/overlay` | Transparent page with no app chrome, so it works as an OBS browser source. |
| **Locale control in the nav, persisted** | nav drawer/footer | Replaces an invisible in-flow selector; the shared label dictionary now drives translated nav entries. |
| **Modal mobile drawer** | nav | Focus trap, `aria-modal`, scroll lock and focus restore. |
| **Event-aware public and signup data** | API | Public fight feed and sign-up target the active event instead of a hard-coded demo event. |

---

## 2. Near-term, high leverage (next 1–3 passes)

### 2.1 Day-of Command Center · `M`
A single `/command` screen for the person running the day: mat states, on-deck
queue, officials on duty vs unassigned contests, schedule drift, incidents,
pending announcements and the same action rail as the home page. This is the
natural home for the rail once it outgrows the dashboard.
*Why:* runners currently bounce between `/mat`, `/control`, `/operations`,
`/audit` and `/schedule` during the busiest hour of the event.

### 2.2 Predictive on-deck times · `M`
Estimate each contest's duration from discipline, rounds, age/belt defaults and
the venue's own recent fights (EWMA over completed bouts), then turn the
schedule into minutes-from-now callouts. Recompute after every result.
*Why:* the existing schedule has drift and projections, but bout length is
still a fixed assumption; realistic estimates reduce waiting and empty mats.
*Sketch:* a pure function in `internal/rules` over completed fights, exposed as
`projectedStart` on the schedule API, tested with golden seeds.

### 2.3 Incident & medical log · `M`
Structured incidents attached to a contest and an entrant: injury, medical
timeout, return-to-play status, guardian notification, DQ reason, follow-up.
Visible to organisers/officials, summarised on the fighter's day sheet, fully
audited.
*Why:* a mat-side injury is currently just a technical result; there is no
record of what happened after.

### 2.4 Fighter self-service pass · `M`
A phone-first page for each fighter: my contests, mat calls, opponent, results,
medals, weigh-in status, QR check-in and consent forms. Most of the data
already exists in `/my-contests`, `/operations` and `/notifications`; this
packages it around the person instead of the table.
*Why:* it is the highest-value phone screen for participants, and the phone
scope already exists.

### 2.5 Backup & restore, one click · `S/M`
"Download venue backup" on `/data` (SQLite file + uploads manifest + version),
plus a guarded restore flow that writes an audit entry and restarts readiness
checks. A single SQLite file is already the design promise; make it a button.
*Why:* offline-first is only as good as the backup story on event day.

### 2.6 Pending-writes UX · `S`
An outbox indicator in the nav: queued count, last error, retry now, discard
(with confirmation). The outbox and idempotency already exist; today they are
invisible to users.

### 2.7 Duplicate-fighter merge · `S`
Detect likely duplicates (same email, name + club + DOB) and merge with a
preview: entries, medals, fights and users repointed in one transaction.
*Why:* real registrations arrive twice; re-importing people currently creates
duplicates by design.

### 2.8 CSV import with a mapping step · `S`
Dry-run the file, show inferred columns and row errors, let the organiser map
columns, then import. The import API exists; this makes it trustworthy for
non-technical users.

---

## 3. Differentiators (3–6 passes each)

### 3.1 Multi-venue federation sync
Venue boxes stay authoritative locally; two or more venues exchange append-only
event logs (scores, check-ins, results) when connectivity allows, with a
deterministic conflict policy and an audit view of merges. This is the deepest
feature the offline-first architecture enables: a national event with several
halls, each surviving its own internet outage.

### 3.2 Rules sandbox & comparison
Load two rule sets side by side, simulate the same fight under each, and diff
the scoring, penalties and tie-breaks. Useful for federations adopting
configurable rules, and a strong demo of the "everything is data" principle.

### 3.3 Mat-side instant replay
Every scoring action is already a ledger entry with a timestamp. Add a compact
replay strip to the official console (jump to event N, ±5 s, corner filter) and
an optional challenge flag per contest, audited like any other call.

### 3.4 Deterministic commentary & highlights
Generate PA/social snippets from the score ledger ("Red scores a takedown,
leading 3–1 with 40 seconds left") and mark highlight moments for export. No
LLM required and fully offline; an optional AI layer could be added later.

### 3.4 Sponsor and media rotation
Display widgets for sponsor slots, lower-thirds, intermission countdowns and
"coming up" cards, driven by the same display builder. Commercial value for
organisers without touching the scoring core.

### 3.5 Public engagement pack
Fighter-of-the-day voting, club leaderboard, "follow this fighter" QR links,
shareable result cards and a live bracket link. Spectators are already a role;
give them something to do.

### 3.6 Scale and durability lab
A harness that seeds, simulates and measures a multi-day, multi-mat event
(thousands of fights) with snapshots and restore drills, so large-event claims
are evidence rather than hope.

---

## 4. Deliberately not doing (for now)

- **Payments/waivers**: needs a gateway and legal review; keep as an external
  integration.
- **Real VAR/video pipeline**: needs media storage and review policy; the
  replay strip above is the useful offline-first slice.
- **LLM in the scoring path**: unacceptable for determinism and offline use.
  Any AI stays advisory and opt-in.
- **MongoDB/SpacetimeDB as primary store**: the relational event ledger is the
  product's integrity story (see the deployment plan).

---

## 5. Suggested order

1. Pending-writes UX, backup/restore, duplicate merge, CSV mapping (trust).
2. Command Center + predictive on-deck (event-day flow).
3. Fighter pass + incident log (people).
4. Replay strip + commentary (spectacle).
5. Multi-venue sync (the big differentiator, only with a real second venue to
   test against).
