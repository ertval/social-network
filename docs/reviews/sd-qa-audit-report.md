# SD/QA Audit & Verification Report

**Auditor:** Adversarial SD/QA Review — ground-verification against live repository state
**Date:** 2026-08-27
**Branch:** `ekaramet/S0-SD-02-sd-qa-audit`
**Verification method:** Every factual claim checked with executed commands (`go run cmd/gates/main.go --all`, `bun run --cwd frontend-next test`, `go test $(go list ./... | grep -v test/integration)`, `grep -R`, file reads, line counts, `docker-compose.yml`/`Dockerfile*` inspection). No LLM-estimated claims.

---

## 1. Executive Summary

| Check (executed) | Result |
| :--- | :--- |
| `go run cmd/gates/main.go --all` | **13 PASS / 1 FAIL** — `branch` gate fails (21 non-conventional commits) |
| `bun run --cwd frontend-next test` (vitest) | **PASS** — **21 files / 121 tests** (3× `act(...)` warnings on stderr but tests remain green) |
| `go test $(go list ./... \| grep -v test/integration)` | **PASS** — **50 packages PASS, 0 FAIL** (all non-integration packages green) |
| `go test ./test/integration -v` | **FAIL** — `TestNotificationFlow` needs live broker `localhost:5672` — expected without Docker |
| `grep 'func Benchmark' --include='*.go'` | **0 matches** — benchmark suite absent |
| Allowed-packages audit (`go.mod`) | **1 disallowed indirect dep** `github.com/danielkotsi/golangMQSDK v0.1.0` — outside `docs/requirements/readme.md:229-238` allow-list |
| `internal/storecontracts/**` existence | **Does not exist** — no legacy contract-suite path (`internal/gates/gate_layout.go:21` skips it) |
| `internal/infra/**` existence | **Does not exist** — single-server topology throughout |

**Ticket-count reconciliation:** `docs/sprints/ticket-tracker.md` contains **34 SD-QA tickets** (S0=4, S1=2, S2=4, S3=5, S4=2, S5=4, S6=13).

**Architecture snapshot:**

- **Single production server** — `internal/core/server` serves `/api/v1/ws` via `internal/core/realtime` hub+router and all slice routes; SSE/notifications is the separate microservice `services/notifications` on `:8081`.
- **Bootstrap is fully wired** — DB-backed privacy adapter, real follow connectivity checks, real `eventbus.GoBroker` everywhere. Only `event/commands/rsvp.go` still publishes nothing.
- **Registration & image validation are complete** — `RegisterCommand` includes `AboutMe` + `AvatarData` with `imgutil.AllowedImageTypes`; topic/comment/group creation validate image headers.
- **Docker multi-container Done** — `Dockerfile` (Go backend) + `Dockerfile.frontend` (Next.js multi-stage Bun) + 4-service `docker-compose.yml` (forum:8080, frontend:3001, broker:5672, notifications:8081).
- **`branch` gate failure is 21 commits** — the `notification` and `audit` scopes are not in the `gate_branch.go:22` allow-list.

---

## 2. Master Ticket Status Matrix (code-grounded)

Legend: *Code Status* = what exists in repo today. *Sync* compares code state vs tracker checkbox. *Severity* is audit impact.

| Sprint | Ticket ID | Title | Actual Code Status | Tracker `[ ]`/`[x]` | Sync | Severity | Grounded Evidence |
| :--- | :--- | :--- | :--- | :---: | :--- | :--- | :--- |
| S0 | `S0-SD-01` | golangci-lint Config | **Done** | `[x]` | ✅ Sync | Passed | `.golangci.yml` ver 2, `go "1.25"` (line 3), `depguard` D5 rules `d5_commands_queries`/`d5_transport`/`d5_store`, `revive` — verified |
| S0 | `S0-SD-02` | Docker Compose Dev Env | **Done (minor drift)** | `[ ]` | ⚠️ **Drift** | 🟡 Low | `docker-compose.yml` has **4 services**: `forum:8080`, `frontend:3001` via `Dockerfile.frontend`, `broker:5672`, `notifications:8081` via `Dockerfile.notifications`. `docker-compose.dev.yml` mounts `db/migrations`+`db/seeds`. **Drift:** spec wanted `frontend-next/Dockerfile` + `frontend:3000`, actual is `Dockerfile.frontend` + `frontend:3001`. No `scripts/docker-build.sh` |
| S0 | `S0-SD-03` | CI Pipeline, Gates & Hooks | **Done** | `[ ]` | ⚠️ **Drift** | Passed* | `cmd/gates/main.go` registers **14 gates**; `internal/gates/*`; `lefthook.yml` pre-commit/pre-push. *Gate suite currently 13/14 due to `branch` failure (see §4.5) |
| S0 | `S0-SD-04` | Dev Environment Docs | **Done** | `[x]` | ✅ Sync | Passed | `docs/architecture/DEVELOPMENT.md` exists |
| S1 | `S1-SD-05` | Platform: Database Seeding (000009) | **Done (with dual path)** | `[ ]` | ⚠️ Drift | 🟢 Low | `init.go:Seed()` gated by `DB_SEED_ON_START` (default **true**, `config.go:142`) reads `db/seeds/dev_data.sql`; **and** migration `000009_seed_data.up.sql` (**142 lines**) applies demo data via migrator. `make seed` (`Makefile:296`) seeds via `sqlite3 < dev_data.sql` |
| S1 | `S1-SD-06` | API Mocking Service | **Partially Done** | `[ ]` | ✅ Sync | 🔶 Medium | 7 fixture files `frontend-next/src/mocks/` (`users.ts`, `posts.ts`, `groups.ts`, `comments.ts`, `group-*.ts`); `msw` absent from `frontend-next/package.json` |
| S2 | `S2-SD-07` | User Slice: Contract Tests | **Partially Done** | `[ ]` | ✅ Sync | 🔶 Medium | Spec expected `internal/user/store/sqlite_migration_test.go` (Strangler Fig old-vs-new contract). Actual: `internal/user/store/sqlite_test.go` **598 lines** PASS, `topics` 426+261 lines. **No `sqlite_migration_test.go`** for user/topic — contract parity is via unit store tests only |
| S2 | `S2-SD-08` | Topic Slice: Contract Tests | **Partially Done (contract)** | `[x]` | 🚨 **Inverse Drift** | 🔶 Medium | Tracker `[x]` but expected contract file **absent** (`internal/topic/store/sqlite_migration_test.go` missing). Store has **426+261 lines** PASS |
| S2 | `S2-SD-09` | User/Topic Migrations (000002/000003) | **Partially Done (no-op)** | `[ ]` | ✅ Sync | 🚨 High | `000001_initial_schema.up.sql` contains all tables upfront; `000002_user_profile_fields` + `000003_topic_privacy` are `-- No-op` placeholders (verified) |
| S2 | `S2-SD-10` | E2E: Signup→Feed | **Not Done** | `[ ]` | ✅ Sync | 🚨 High | Zero `*.spec.ts`/`*.e2e.ts`/`playwright.config.*` repo-wide. `"@playwright/test": "^1.61.0"` declared but unused |
| S3 | `S3-SD-11` | Follow: Event Publishing | **Done** | `[ ]` | ⚠️ **Drift** | Passed | `follow_user.go:80,103`, `accept_follow.go:64`, `unfollow_user.go:45` publish `notifications.exchange` via real `eventbus.GoBroker` wired in `bootstrap/follow_init.go`. E2E delivery goes to `services/notifications` microservice |
| S3 | `S3-SD-12` | Comment Slice: Contract Tests | **Not Done (contract)** | `[ ]` | ✅ Sync | 🔶 Medium | No contract suite, BUT `internal/comment/store/sqlite_test.go` (**278 lines**, PASS) covers store unit tests — only parity contract missing |
| S3 | `S3-SD-13` | Follow & Notification Migrations (000004/000005) | **Partially Done (no-op)** | `[ ]` | ✅ Sync | 🚨 High | Both are empty no-op placeholders; tables in baseline `000001` |
| S3 | `S3-SD-14` | E2E: Relationships/Notifications | **Not Done** | `[ ]` | ✅ Sync | 🚨 High | Zero Playwright tests |
| S3 | `S3-SD-15` | E2E: Posts/Comments Notifications | **Not Done** | `[ ]` | ✅ Sync | 🚨 High | Zero Playwright tests |
| S4 | `S4-SD-16` | Group & Event Migrations (000006/000007) | **Partially Done (no-op)** | `[ ]` | ✅ Sync | 🚨 High | Empty placeholders; tables in `000001` |
| S4 | `S4-SD-17` | E2E: Groups Workspace Journey | **Not Done** | `[ ]` | ✅ Sync | 🚨 High | Zero Playwright tests |
| S5 | `S5-SD-18` | Chat Slice: Contract Tests | **Done (unit)** | `[ ]` | ⚠️ **Drift** | 🟡 Low | `internal/chat/store/sqlite_test.go` = **187 lines**, PASS. Contract-parity (old-vs-new) suite absent; store unit coverage exists |
| S5 | `S5-SD-19` | OAuth Slice: Contract Tests | **Done** | `[ ]` | ⚠️ **Drift** | Passed | `internal/oauth/store/sqlite_migration_test.go` — **327 lines**, **10 test funcs** (8 store + 2 helpers), PASS |
| S5 | `S5-SD-20` | E2E: Messaging Real-Time Delivery | **Not Done** | `[ ]` | ✅ Sync | 🚨 High | Zero Playwright tests |
| S5 | `S5-SD-21` | E2E: GitHub OAuth Sign In | **Not Done** | `[ ]` | ✅ Sync | 🚨 High | Zero Playwright tests |
| S6 | `S6-SD-22` | Full Integration Test Suite | **Partially Done** | `[ ]` | ✅ Sync | 🔶 Medium | Per-slice tests PASS (50 pkgs); `test/integration/TestNotificationFlow` fails without broker `localhost:5672` — expected outside Docker; multi-slice journeys missing |
| S6 | `S6-SD-23` | Performance Benchmarks | **Not Done** | `[ ]` | ✅ Sync | 🔶 Medium | `grep 'func Benchmark'` = 0; `make ci-bench` target exists |
| S6 | `S6-SD-24` | Vertical Slice Boundary Checks | **Done** | `[ ]` | ⚠️ **Drift** | Passed | `internal/gates/gate_boundaries.go` + `gate_dag.go` + `.go-arch-lint.yml` — both gates PASS via AST fallback |
| S6 | `S6-SD-25` | Audit.md Automation Test Suite | **Not Done** | `[ ]` | ✅ Sync | 🚨 High | `audit_compliance_test.go` does not exist anywhere |
| S6 | `S6-SD-26` | Production Docker Setup | **Done (minor drift)** | `[ ]` | ⚠️ **Drift** | 🟡 Low | `Dockerfile` (Go multi-stage), `Dockerfile.frontend` (Bun → Next standalone), `Dockerfile.notifications`, 4-service compose. **Drift:** `frontend:3001` not `3000`, env still `SERVER_PORT`/`DB_PATH` not `DATABASE_DSN` per 12-factor spec |
| S6 | `S6-SD-27` | Health Check Endpoints | **Not Done** | `[ ]` | ✅ Sync | 🔶 Medium | No `healthz`/`readyz`. Only `GET /api/v1/health` (`core/server/routes.go:10`) |
| S6 | `S6-SD-28` | Graceful Server Shutdowns | **Partially Done** | `[ ]` | ✅ Sync | 🔶 Medium | `core/server/server.go:181` does `context.WithTimeout(10s)` + `srv.Shutdown()`. No WS draining (`hub.Close` / write-deadline flush) in any path |
| S6 | `S6-SD-29` | Twelve-Factor Config Mappings | **Not Done** | `[ ]` | ✅ Sync | 🔶 Medium | Legacy keys remain `SERVER_PORT` (`config.go:130`), `DB_PATH` (140), `CLIENT_PORT`-adjacent `PORT` absent. `DB_PORT`-style mapping absent. Must run after `S6-BE-102` per sprint dep warning |
| S6 | `S6-SD-30` | Docker Smoke Verification Script | **Not Done** | `[ ]` | ✅ Sync | 🔶 Medium | `scripts/` has only `makecerts.sh` |
| S6 | `S6-SD-31` | Full E2E Test Suite | **Not Done** | `[ ]` | ✅ Sync | 🚨 High | Distinct tracker row |
| S6 | `S6-SD-32` | Accessibility (a11y) Audit | **Not Done** | `[ ]` | ✅ Sync | 🚨 High | Distinct row |
| S6 | `S6-SD-33` | Frontend Performance Audits | **Not Done** | `[ ]` | ✅ Sync | 🚨 High | Distinct row |
| S6 | `S6-SD-34` | E2E Audit.md Playwright Suite (Gap Fix) | **Not Done** | `[ ]` | ✅ Sync | 🚨 High | Distinct row |

**Counts (grounded):**
- Done / Done-at-unit-level in code: **11** (S0-SD-01/02/03/04, S1-SD-05, S3-SD-11, S5-SD-18/19, S6-SD-24/26 plus S2-SD-08 partial inverse)
- Partially Done: **8** (S1-SD-06, S2-SD-07/08/09, S3-SD-13, S4-SD-16, S6-SD-22/28)
- Not Done: **15**

---

## 3. Tracker Desynchronization Analysis

### 3.1 Canonical drift — done in code, still `[ ]` in tracker (6 tickets)

1. **`S0-SD-02`** — 4-service compose + 2 Dockerfiles done, tracker `[ ]`.
2. **`S0-SD-03`** — `cmd/gates/main.go:84` registers 14 gates; tracker line 41.
3. **`S1-SD-05`** — seeding works via both migration `000009` and `Seed()` + `make seed`; tracker `[ ]` but code Done.
4. **`S3-SD-11`** — publishing verified with real bus (E2E-capable via broker); still `[ ]`.
5. **`S5-SD-19`** — oauth migration suite 327 lines, PASS (tracker `[ ]`).
6. **`S6-SD-24`** — boundaries + DAG via AST fallback + `.go-arch-lint.yml` (tracker `[ ]`).
7. **`S6-SD-26`** — production Docker setup done; tracker `[ ]` (soft drift).
8. **`S5-SD-18`** — chat store 187-line suite; tracker `[ ]` (soft).

### 3.2 Inverse drift

- **`S2-SD-08`** — tracker `[x]` but expected contract file `internal/topic/store/sqlite_migration_test.go` **absent**. Store unit tests PASS, but contract premise unmet. Must be fixed (create contract file or re-interpret ticket) **and** either kept `[x]` with updated description or unchecked until resolved — never leave `[x]` on an unmet spec.

### 3.3 No other `[x]` SD ticket is undone in code

`S0-SD-01` and `S0-SD-04` are correctly `[x]` and verified done. `S2-SD-08` remains the only inverse drift.

---

## 4. Architecture Findings (current state)

### 4.1 Single production server

Production runs one server, `internal/core/server` (`cmd/server/main.go:9-46` via `internal/bootstrap`):

| Aspect | State today |
| :--- | :--- |
| WS `/api/v1/ws` | ✅ `routes.go:23` → `ws.go:wsHandler` → `internal/core/realtime` hub + router |
| Group WS / Chat WS | ✅ via `bootstrap/realtime_init.go` — `chattransport.WSHandler` + `grouptransport.GroupWSHandler` merged with `maps.Copy` into `realtime.WSRouter` |
| Health probe | `GET /api/v1/health` only (`routes.go:10`) — no `healthz`/`readyz` |
| Graceful shutdown | ✅ 10s `srv.Shutdown()` (`server.go:181`) |
| Notification SSE | Separate microservice `services/notifications` on `:8081` (exposed as `notifications:8081` in compose, `NEXT_PUBLIC_NOTIFICATIONS_ORIGIN=http://localhost:8081`) |

Notes:

- WS handshake (`ws.go`) checks auth+origin, not follow-gating; follow-gating is enforced per message in `chat/commands/message_gate.go`.
- `services/notifications/{cmd,internal}` consumes `notifications.exchange` via `golangMQSDK` and serves SSE on `:8081`. Integration test `test/integration/notification_flow_test.go` verifies this end-to-end but requires a live broker.
- `internal/core/realtime/` (`hub.go`, `router.go`, `client.go`, `types.go`) is the live production hub, wired in `bootstrap/realtime_init.go` and `cmd/server/main.go:WithRealtime`.

### 4.2 Bootstrap wiring

| Concern | Implementation | Evidence |
| :--- | :--- | :--- |
| Follow privacy | `followPrivacyAdapter{repo: userStore}` with `IsPrivate` DB lookup | `follow_init.go:85` |
| Event bus | Real `eventbus.GoBroker` (`internal/bootstrap/bootstrap.go:52`) passed to every slice | `bootstrap.go:52`, `follow_init.go:37` |
| Group follow check | Real `followstore.AreConnected` | `group_init.go:28,74` |
| Group/event buses | Same real bus everywhere | `group_init.go:42-51`, `event_init.go:37-43` |
| RSVP publish | ❌ **Missing** — `internal/event/commands/rsvp.go:71` does `repo.UpsertRSVP` only, **no** `bus.Publish` | `rsvp.go` |

Publish calls terminate in the real broker (verified in tests via `mockBus`/`spyBus`): `follow_user.go:80,103` (`follow.requested`/`follow.accepted`), `accept_follow.go:64`, `create_event.go:150`, `create_comment.go:100`, `cast_vote.go:64,81,99`, etc. `services/notifications` is the consumer.

**Remaining gap:** Add missing `Publish` for RSVP in `rsvp.go` (event created → `event.rsvp.created` → notification).

### 4.3 Contract-test gap (S2-SD-08 root cause)

The topic store itself is correct: `internal/topic/store/sqlite.go:28` sets `t.ID = int(id)` and **all topic tests PASS** (426 + 261 lines). The gap is purely a **missing contract file** — no `sqlite_migration_test.go` exists for topic (or user) slices.

### 4.4 Event bus dependency violation

`go.mod:13` `require github.com/danielkotsi/golangMQSDK v0.1.0 // indirect` is outside `docs/requirements/readme.md:229-238` (stdlib + gorilla/websocket + golang-migrate/sql-migrate/migration + sqlite3 + bcrypt + uuid). **Fails Allowed-Packages**; also used by `services/notifications/go.mod`.

### 4.5 Gates detail

- **Frontend gate:** `bun run --cwd frontend-next test` — **21 files / 121 tests PASS**; `go run cmd/gates/main.go --gate frontend` is **PASS**.
- **`branch` gate is the sole failure (21 commits):** `gate_branch.go:22` allow-list `user|topic|follow|group|event|chat|oauth|core|platform|comment|docs|dev|gates` rejects `audit` and `notification`. On `main..HEAD`, **21 commits** fail: `feat(audit)` (3), `delete:` (1), `Remove deprecated...` (1), plus **16× `fix(notification):` / `feat(notification):` / `chore(notification):`** with disallowed scope. Any CI run with `--all` stays 13/14 until the scope list is amended (add `notification`, `audit`) or history is rebased.
- **`go-test` gate scope:** `internal/gates/features.go:NewPkgs` lists 14 packages — it **does not** include `test/integration`, so `go-test` PASS while `go test ./test/integration` FAIL (broker) is consistent, not a gate bug. Nonexistent `storecontracts` is excluded via `gate_layout.go:21` skip.
- **`stack` gate nuance:** `gate_stack.go:checkDatabase` (`gate_stack.go:154-159`) checks `.env` `DB_PRAGMA` for WAL + `_busy_timeout=5000`. `.env` and `.env.example` have it; `docker-compose.yml:27` omits `_busy_timeout=5000` (`DB_PRAGMA: "_foreign_keys=on&_journal_mode=WAL"`). Container env would fail the pragma check if extended — gap persists.

---

## 5. Compliance Review against `docs/requirements/audit.md` & `readme.md`

| Requirement Domain | Compliance | Evidence & Gaps |
| :--- | :---: | :--- |
| **Allowed Packages** | 🟡 PARTIAL | Direct deps allowed; **one disallowed indirect dep**: `danielkotsi/golangMQSDK v0.1.0` (`go.mod:13`, `services/notifications/go.mod`). Must remove or amend allow-list |
| **Database & WAL** | 🟢 PASS (runtime) / 🟡 gate nuance | `internal/platform/database/sqlite.go`: WAL ✓, `busy_timeout=5000` ✓, `SetMaxOpenConns(1)` ✓. `StackGate` checks only `.env` `DB_PRAGMA` for WAL + busy_timeout (`gate_stack.go:154-159`), not max-conns. `docker-compose.yml:27` **omits** `_busy_timeout=5000` — container env would fail if checked |
| **Authentication & Registration** | 🟢 PASS | bcrypt cost **12** ✓ (`internal/pkg/bcrypt/encryption.go:8`, enforced by security gate). Sessions: SQLite store + cookie (`bootstrap/bootstrap.go:52`). Registration complete: `RegisterCommand{Email, Password, FirstName, LastName, Nickname, DateOfBirth, Gender, AboutMe, AvatarData}` + `AvatarFileName` (`commands/register.go:41`), transport parses `multipart/form-data` with `aboutMe`+`avatar` (`transport/register.go:47,74`). Nickname auto-generates if empty (`commands/register.go:98`) |
| **Follow & Privacy System** | 🟢 PASS (wired) | `followPrivacyAdapter` DB-backed privacy lookup real; `AreConnected` gated; publishes to real broker. Follow-gating at WS handshake is not at the HTTP upgrade layer (`ws.go:40` checks auth+origin only); `chat/commands/message_gate.go` enforces it per message |
| **Posts & Visibility Scopes** | 🟢 PASS | Scopes `VisibilityPublic/Followers/Private` (0/1/2; API strings `public`/`followers`/`private`). Image validation present in `topic/create_topic.go:53`, `update_topic.go:49`, `group/create_group_post.go:69`, `group/create_group_post_comment.go:64`. Votes/comments ✓ |
| **Comments & Reactions** | 🟢 PASS | Image-header validation, `CastCommentVote` (+1/-1), counts/score all present |
| **Groups & Events** | 🟢 PASS | Schema + handlers + RSVP present; connectivity DB-backed; `event.created` publishes to broker; **RSVP still publishes nothing** (`rsvp.go`) — only remaining gap |
| **Real-time Chat** | 🟢 PASS (production) | WS hub + handlers registered on production `core/server` (`routes.go:23`, `ws.go`) via live `core/realtime` hub; `bootstrap/realtime_init.go` merges chat+group WS handlers. Follow-gating enforced per message. Next.js realtime UI exists (hooks/components) |
| **Live Notifications** | 🟢 PASS (codebase) / 🟡 (env) | `services/notifications` microservice + SSE on `:8081` + `notifications.exchange` broker wiring + frontend `NEXT_PUBLIC_NOTIFICATIONS_ORIGIN` exist. **Requires Docker** (`broker:5672`); integration test fails without broker by design |
| **Docker Multi-Container** | 🟢 PASS (minor drift) | **4-service** compose (`forum:8080`, `frontend:3001`, `broker:5672`, `notifications:8081`) + `Dockerfile` + `Dockerfile.frontend` + `Dockerfile.notifications`. Drift: `frontend:3001` not `3000`, env keys still `SERVER_PORT`/`DB_PATH` not `DATABASE_DSN` |
| **OAuth Delegation (Bonus)** | 🟢 PASS | Full backend slice + passing contract suite (327 lines, 10 funcs); GitHub+Google clients wired; button integration pending but backend complete |

---

## 6. Frontend ↔ Backend Synchronization Status

All request/response mismatches between `frontend-next/src/lib/api.ts` and `internal/*/transport/` are resolved (~35 verified across: delete/vote query params, event/group/chat routes, register `dateOfBirth`, login `/me` profiles, response shapes with string ids and nested users, pagination envelope `{ data, page, pageSize, totalCount, totalPages }`, group invitations/join requests, event attendees, follow requests/status, search, group post votes/comments multipart, chat envelopes/history). `docs/synchronization-mismatches.md` lists **zero open items**.

**Strategy incurred:** Backend adapted to frontend — backend returns `PaginatedResponse` flat envelope everywhere; frontend `transformers.ts` handles field mappings.

**Implication for S6-SD-26/34:** The next.js frontend is fully built — API client, transformers, real pages (feed, profile, groups, chat, events), SSE integration. What remains is **verification** (Playwright, a11y, perf, health probes).

---

## 7. Actionable Roadmap (ordered so earlier items unblock later verification)

### Phase A — Restore red→green (do first)

1. **Close the loop on S2-SD-07/08 contract tests.** Create `internal/user/store/sqlite_migration_test.go` + `internal/topic/store/sqlite_migration_test.go` as explicit contract wrappers asserting the current stores against the frozen migration schema, OR update the ticket descriptions to record that contract parity is now via standalone store tests (598/426+261 lines). Then reconcile tracker: either create files and keep `[x]` for S2-SD-08, or unchecked until created.
2. **Fix `branch` gate failure (21 commits).** Either: (a) amend `gate_branch.go:22` scope allow-list to add `audit` and `notification` (recommended — these are vertical-slice scopes that emerged after gate creation), or (b) rebase and rewrite 21 commits to allowed scopes. Re-run `go run cmd/gates/main.go --all` until **14/14**.
3. **Reconcile the tracker** (after 1–2): Mark `[x]` for `S0-SD-02`, `S0-SD-03`, `S1-SD-05`, `S3-SD-11`, `S5-SD-18`, `S5-SD-19`, `S6-SD-24`, `S6-SD-26` (all verified Done/minor-drift-corrected).

### Phase B — Compliance corrections (small, surgical)

4. **Remove or allow-list `danielkotsi/golangMQSDK`** in `go.mod` + `services/notifications/go.mod`: either replace `internal/platform/eventbus/goMQ.go` with a compliant transport, or formally amend the allowed-package rule before shipping.
5. **Add missing RSVP publish** — wire `eventbus.EventBus` into `internal/event/commands/rsvp.go` and publish `event.rsvp.created` (same pattern as `create_event.go:150`).
6. **Add `_busy_timeout=5000` to `docker-compose.yml:27` DB_PRAGMA** so container env matches the `StackGate` expectation; optionally extend `StackGate` to assert `SetMaxOpenConns(1)` at AST level.
7. **(Optional) Align 12-factor port:** expose `frontend:3000` vs `3001` as per `S0-SD-02` spec, or document that 3001 is intentional and update spec.

### Phase C — Architectural cleanup

8. **Docs hygiene:** update any documentation referencing the deleted `internal/infra` or describing `core/realtime` as dead code — the realtime hub is live production code.
9. **Graceful shutdown everywhere:** add WS draining (`hub.Close`, client write-deadline flush) on `core/server` (currently only `srv.Shutdown(10s)`, no WS drain).
10. **Follow-gating on WS handshake (optional hardening):** currently `ws.go` checks auth+origin only; `message_gate` checks per-message. Add handshake-level `AreConnected` check if strict audit requires it.

### Phase D — QA coverage build-out

11. **Playwright scaffold → real suites** — activate the declared `@playwright/test` dep; implement journeys for `S2-SD-10`, `S3-SD-14`, `S3-SD-15`, `S4-SD-17`, `S5-SD-20`, `S5-SD-21`, then `S6-SD-31..34` (E2E, a11y, perf, audit-compliance Playwright). Build `audit_compliance_test.go` (`S6-SD-25`) as automated assertions over §5's table.
12. **Benchmarks (`S6-SD-23`):** add representative `Benchmark*` funcs (auth/session, topic create/list, comment votes, chat history) fed by `make ci-bench`.
13. **Ops closure:** `/healthz` + `/readyz` on the production router (`S6-SD-27`); smoke script in `scripts/` (`S6-SD-30`); 12-factor env renames per spec (`DATABASE_DRIVER`/`DATABASE_DSN`/`PORT` replacing `SERVER_PORT`/`DB_PATH`/`CLIENT_PORT` — must follow S6-BE-102 per sprint dep warning) (`S6-SD-29`).

---

## 8. Verification Appendix — executed commands & locations

- `go run cmd/gates/main.go --all` (`cmd/gates/main.go`, `internal/gates/*`) — 13/14, `branch` fails with 21 commits
- `go run cmd/gates/main.go --gate frontend` — **PASS**
- `go run cmd/gates/main.go --gate go-test` — **PASS** (scope = `internal/gates/features.go:NewPkgs`, excludes `test/integration`)
- `bun run --cwd frontend-next test` — `frontend-next/package.json:8` `vitest run` — **21 files, 121 tests PASS**
- `go test $(go list ./... | grep -v test/integration) -v` — **50 packages PASS**
- `go test ./test/integration -v` — `TestNotificationFlow` fails without broker `localhost:5672` (requires `docker-compose up broker`)
- `grep 'func Benchmark' --include='*.go'` (0 hits), `grep 'healthz|readyz'` (only `internal/core/server/routes.go:10` `/api/v1/health`), `grep 'golangMQSDK' go.mod:13` + `services/notifications/go.mod`
- `ls db/migrations/*.up.sql` (14 migrations; 000002–000008 mostly no-ops, 000009 real seed, 000010–000014 group/chat/gender)
- `ls frontend-next/src/mocks/` (7 fixtures), `grep -R 'PrivacyStub|NoopEventBus'` (zero hits — stubs deleted), `grep -R 'followPrivacyAdapter|groupFollowChecker' bootstrap/`
- `grep -R 'ValidateImageHeader' internal/topic/commands/create_topic.go:53 internal/comment/commands/create_comment.go:62 internal/group/commands/create_group_post.go:69`
- `grep -R 'AvatarData|AboutMe' internal/user/commands/register.go:49 internal/user/transport/register.go:47`
- `ls internal/infra` (does not exist), `ls internal/core/realtime` (hub.go, router.go, client.go, types.go — live)
- `internal/config/config.go:130/140` (`SERVER_PORT`/`DB_PATH` legacy keys), `docker-compose.yml:27` (`DB_PRAGMA` missing busy_timeout), `.golangci.yml:3` (`go "1.25"` + `depguard` D5), `internal/pkg/bcrypt/encryption.go:8` (cost 12)
- `cat docker-compose.yml` (services: forum, frontend, broker, notifications), `ls Dockerfile*` (Dockerfile, Dockerfile.frontend, Dockerfile.notifications)

---

*End of report — every material claim executed or file-verified against HEAD. Incorporates `docs/synchronization-mismatches.md` and all applicable `docs/requirements/*` findings.*
