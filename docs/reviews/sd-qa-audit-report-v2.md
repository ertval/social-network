# Comprehensive SD/QA Adversarial Code Audit & Verification Report — v2 (Grounded)

**Auditor:** Adversarial SD/QA Review Multi-Agent Team
**Verification:** Every claim below was independently re-verified against the actual repository state by 4 adversarial agents plus direct execution of `go run cmd/gates/main.go --all` and `go test ./internal/storecontracts/...`.
**Supersedes:** `docs/reviews/sd-qa-audit-report.md` (v1 contained several materially false claims — see §7 for the corrections ledger).
**Date:** 2026-08-27
**Branch:** `ekaramet/S0-SD-02-sd-qa-audit`

---

## 1. Executive Summary

An adversarial, code-level verification was conducted across **all 34 SD-QA tickets** spanning Sprints 0 through 6 (`docs/sprints/ticket-tracker.md`: S0=4, S1=2, S2=4, S3=5, S4=2, S5=4, S6=13). Note that v1 of this report claimed "16 tickets" — a miscount of its own matrix.

### Verified non-negotiable facts (reproduced during this audit)

| Command | Actual Result |
| :--- | :--- |
| `go run cmd/gates/main.go --all` | ❌ **13 PASS / 1 FAIL** (14 gates total; `frontend` gate fails — `bun run test` → vitest `TypeError: React.act is not a function` in `frontend-next/src/app/page.test.tsx`, 2 test files / 4 tests failed) |
| `go test ./internal/storecontracts/...` | ❌ **FAIL** — `internal/storecontracts/topic` fails 4 legacy-path subtests; `user` ok (cached), `oauth/store` ok |
| Backend unit tests | Pass everywhere except `internal/storecontracts/topic` |

> v1 claimed "14/14 PASS" and "unit/store tests pass". Both claims were false in this checkout and are corrected throughout this document.

---

## 2. Master Ticket Status Matrix

Legend: Code status is what actually exists in the repo. "Sync" compares code state vs tracker checkbox `[x]`/`[ ]`.

| Sprint | Ticket ID | Title | Actual Code Status | Sync | Severity | Evidence |
| :--- | :--- | :--- | :---: | :---: | :--- | :--- |
| S0 | `S0-SD-01` | golangci-lint Config | Done | ✅ | Passed | `.golangci.yml`: `go "1.25"` (line 4), `depguard` D5 rules (`d5_commands_queries`, `d5_transport`, `d5_store`), `revive` |
| S0 | `S0-SD-02` | Docker Compose Dev Env | Partially Done | ✅ | 🔶 Medium | Single `forum` service runs Go backend `:8080` + legacy Go client `:3001` (`docker-compose.dev.yml`, `docker-compose.yml`). `frontend-next/Dockerfile` does not exist. Dev compose also contains a dead mount `./frontend-next:/app/frontend:ro` |
| S0 | `S0-SD-03` | CI Pipeline, Gates & Hooks | **Done** | ⚠️ **Drift** | Passed | `cmd/gates/main.go` registers exactly 14 gates; `internal/gates/*`; `lefthook.yml` pre-commit/pre-push. **Caveat:** currently 13/14 due to failing `frontend` gate |
| S0 | `S0-SD-04` | Dev Environment Docs | Done | ✅ | Passed | `docs/architecture/DEVELOPMENT.md` |
| S1 | `S1-SD-05` | Platform: Database Seeding (000009) | Implemented (diverged) | ⚠️ **Soft Drift** | 🟡 Low | Feature is functional: `Seed()` in `internal/platform/database/init.go:44` gated by `DB_SEED_ON_START` (default **true**, `config.go:142`), DML in `db/seeds/dev_data.sql`, `make seed` target (Makefile:296). Migration `000009_seed_data.up.sql` is a deliberate no-op. Only divergence from ticket: seed data lives outside the migration |
| S1 | `S1-SD-06` | API Mocking Service | Partially Done | ✅ | 🔶 Medium | 7 fixture files in `frontend-next/src/mocks/`; `msw` absent from `frontend-next/package.json` |
| S2 | `S2-SD-07` | User Slice: Contract Tests | **Done** | ⚠️ **Drift** | Passed | `internal/storecontracts/user/migration_contract_test.go` (457 lines, package `ok`) |
| S2 | `S2-SD-08` | Topic Slice: Contract Tests | **Broken** | 🚨 **Inverse Drift** | 🚨 **High** | Tracker marked `[x]` (tracker line 127) but `internal/storecontracts/topic/migration_contract_test.go` (516 lines) **fails 4 legacy subtests**: CreateTopic doesn't set ID (line 240), DeleteTopic/UpdateTopic "ID 0 not found" (lines 304/384), GetImagePath "no rows" (line 441). Marked-done-but-broken — the mirror image of tracker drift |
| S2 | `S2-SD-09` | User/Topic Migrations (000002/000003) | Partially Done | ✅ | 🚨 High | Schema consolidated upfront in `db/migrations/000001_initial_schema.up.sql` (252 lines); `000002`–`000003` are `-- No-op` placeholders |
| S2 | `S2-SD-10` | E2E: Signup→Feed | Not Done | ✅ | 🚨 High | Zero `*.spec.ts`/`*.e2e.ts`/`playwright.config*` repo-wide. Nuance: `"@playwright/test": "^1.61.0"` is declared in `frontend-next/package.json` but unused |
| S3 | `S3-SD-11` | Follow: Event Publishing | Done (Unit) | ⚠️ Soft Drift | 🔶 Medium | `follow_user_test.go` asserts `follow.requested`/`follow.accepted`; `accept_follow_test.go` asserts `follow.accepted`. End-to-end delivery impossible: bootstrap wires `NoopEventBus` and no consumer exists in production server |
| S3 | `S3-SD-12` | Comment Slice: Contract Tests | Not Done (contract) | ✅ | 🔶 Medium | No contract suite exists, BUT `internal/comment/store/sqlite_test.go` (278 lines) provides store unit tests and passes — only *contract parity* testing is missing |
| S3 | `S3-SD-13` | Follow & Notification Migrations (000004/000005) | Partially Done | ✅ | 🚨 High | Both are empty no-op placeholders; tables live in baseline `000001` |
| S3 | `S3-SD-14` | E2E: Relationships/Notifications | Not Done | ✅ | 🚨 High | Zero Playwright tests |
| S3 | `S3-SD-15` | E2E: Posts/Comments Notifications | Not Done | ✅ | 🚨 High | Zero Playwright tests |
| S4 | `S4-SD-16` | Group & Event Migrations (000006/000007) | Partially Done | ✅ | 🚨 High | Empty no-op placeholders; tables upfront in `000001` |
| S4 | `S4-SD-17` | E2E: Groups Workspace Journey | Not Done | ✅ | 🚨 High | Zero Playwright tests |
| S5 | `S5-SD-18` | Chat Slice: Contract Tests | Not Done | ✅ | 🚨 High | `internal/chat/store/sqlite.go` = 449 lines, directory contains **zero** test files |
| S5 | `S5-SD-19` | OAuth Slice: Contract Tests | **Done** | ⚠️ **Drift** | Passed | `internal/oauth/store/sqlite_migration_test.go` (258 lines), exactly **8 test functions**, package `ok`. Full slice exists beyond tests (`commands/initiate.go`, `callback.go`, `transport/http.go`, `store/sqlite.go`) |
| S5 | `S5-SD-20` | E2E: Messaging Real-Time Delivery | Not Done | ✅ | 🚨 High | Zero Playwright tests |
| S5 | `S5-SD-21` | E2E: GitHub OAuth Sign In | Not Done | ✅ | 🚨 High | Zero Playwright tests |
| S6 | `S6-SD-22` | Full Integration Test Suite | Partially Done | ✅ | 🔶 Medium | Per-slice unit/store/transport tests exist; multi-slice journeys missing; current run fails on `storecontracts/topic` |
| S6 | `S6-SD-23` | Performance Benchmarks | Not Done | ✅ | 🔶 Medium | `grep 'func Benchmark'` over all `*.go` = 0 matches |
| S6 | `S6-SD-24` | Vertical Slice Boundary Checks | **Done** | ⚠️ **Drift** | Passed | `internal/gates/gate_boundaries.go`, `gate_dag.go`, `.go-arch-lint.yml` — both gates PASS via AST fallback |
| S6 | `S6-SD-25` | Audit.md Automation Test Suite | Not Done | ✅ | 🚨 High | `audit_compliance_test.go` does not exist |
| S6 | `S6-SD-26` | Production Docker Setup | Not Done | ✅ | 🚨 High | Root `Dockerfile` builds `/bin/server` + `/bin/client`, `EXPOSE 8080 3001`; single monolith compose; no Next.js image |
| S6 | `S6-SD-27` | Health Check Endpoints | Not Done | ✅ | 🔶 Medium | No `healthz`/`readyz` anywhere in Go code. Context: `GET /api/v1/health` DOES exist on both servers (`core/server/routes.go:11`, `infra/http/server.go:138`) but is not the required liveness/readiness pair |
| S6 | `S6-SD-28` | Graceful Server Shutdowns | Partially Done | ✅ | 🔶 Medium | Core server: `context.WithTimeout(..., 10*time.Second)` + `srv.Shutdown()` (`core/server/server.go:180`). **The other server (`internal/infra/http/server.go`) has NO graceful shutdown at all** — only a ratelimiter `Close()`. No WS draining anywhere |
| S6 | `S6-SD-29` | 12-Factor Config Mappings | Not Done | ✅ | 🔶 Medium | Legacy keys remain: `SERVER_PORT` (`config.go:130`), `DB_PATH` (`config.go:140`); `.env.example` still uses them plus `CLIENT_PORT=3000`. No DB_PORT-style mapping exists |
| S6 | `S6-SD-30` | Docker Smoke Verification Script | Not Done | ✅ | 🔶 Medium | `scripts/` contains only `entrypoint.sh`, `makecerts.sh`, `runMQbroker.sh` |
| S6 | `S6-SD-31` | Full E2E Test Suite | Not Done | ✅ | 🚨 High | Distinct ticket in tracker — v1 wrongly collapsed these four rows into one |
| S6 | `S6-SD-32` | Accessibility (a11y) Audit | Not Done | ✅ | 🚨 High | Distinct ticket |
| S6 | `S6-SD-33` | Frontend Performance Audits | Not Done | ✅ | 🚨 High | Distinct ticket |
| S6 | `S6-SD-34` | E2E Audit.md Playwright Suite (Gap Fix) | Not Done | ✅ | 🚨 High | Distinct ticket |

---

## 3. Tracker Desynchronization Analysis (corrected)

Fully-implemented-in-code-but-unchecked (`[ ]`) — the canonical drift set, now verified complete:

1. **`S0-SD-03`** — `cmd/gates/main.go` + `internal/gates/` + `lefthook.yml` (tracker line 41)
2. **`S2-SD-07`** — user contract test passes (tracker line 126)
3. **`S5-SD-19`** — oauth contract test passes, 8 scenarios (tracker line 289)
4. **`S6-SD-24`** — boundaries + DAG gates (tracker line 326)

Soft drift (implemented but diverged from ticket spec, left intentionally open):

- **`S1-SD-05`** — seeding works end-to-end but was moved out of migration `000009` into `db/seeds/dev_data.sql` + `init.go:Seed()`.
- **`S3-SD-11`** — publishing verified at unit level only; bus is a no-op so E2E delivery is unachievable today.

**Inverse drift (new finding, missed by v1):**

- **`S2-SD-08`** — tracker says `[x]` (done) but its test suite currently **fails**. Must be fixed in code or unchecked before any reconciliation.

No checked `[x]` SD ticket besides `S2-SD-08` is actually undone in code.

---

## 4. Architecture Findings (corrected — includes what v1 got wrong)

### 4.1 Dual-server reality (biggest v1 miss)

There are **two HTTP servers**:

| Aspect | `internal/core/server` (production — `cmd/server/main.go`) | `internal/infra/http/server.go` (legacy/alternate) |
| :--- | :--- | :--- |
| WS `/api/v1/ws` | ❌ not registered | ✅ registered (server.go:428) with `internal/infra/ws` hub + chat handlers |
| SSE notifications stream | ❌ not registered | ✅ registered `/notifications/stream` (server.go:387) → `streamNotificationHandler.go:37` (`text/event-stream`), backed by `internal/app/notifications/` commands/queries/notifier |
| Notification REST + mark-read | ❌ | ✅ |
| Graceful shutdown | ✅ 10 s | ❌ none |

Consequences:

- **Production truly lacks `/ws` and the notification stream** — confirmed at the entrypoint level.
- v1's claims "*SSE stream is unbuilt*" and "*notification slice is empty*" were **factually wrong**: `internal/notification/` is indeed an empty scaffold (only `package notification` + `.gitkeep`s), but the real implementation lives in `internal/app/notifications/` and IS wired in `infra/http/server.go`. The gap is **production wiring**, not existence.
- Frontend consumer already exists: `frontend/static/js/navbar.js:413` opens `new EventSource('/api/v1/notifications/stream', ...)`.
- `internal/core/realtime/` (hub/router/client/types) exists but is **never imported by anything except its own test**. It is duplicate unwired code.

### 4.2 Bootstrap stubbing (verified accurate)

- `follow_init.go:17-18`: wires `&follow.PrivacyStub{}` (always `(false, nil)` — `internal/follow/follow.go:43-47`) and `&follow.NoopEventBus{}` (`follow.go:51-55`).
- `group_init.go:62-66`: `groupFollowChecker.AreConnected` returns `(true, nil)` always. `groupEventBus{}` and `eventEventBus{}` are no-ops too.
- Publish calls DO exist — e.g. `follow_user.go:51,61`, `request_join.go:66`, `invite_member.go:87`, `create_event.go:125` (`event.created`), `create_comment.go:67`, `cast_vote.go:57/62` — they all terminate in no-op buses. `internal/event/commands/rsvp.go` publishes **nothing at all**.
- A real AMQP-based bus **exists** (`internal/platform/eventbus/goMQ.go`, using `danielkotsi/golangMQSDK`) but is exercised only by its own test — never wired in production.

### 4.3 Event bus dependency violation

`go.mod` requires `github.com/danielkotsi/golangMQSDK v0.1.0 // indirect` — outside the allowed list in `docs/requirements/readme.md:229-238` (stdlib, gorilla/websocket, sqlite3, bcrypt/golang.org/x/crypto, uuid). The allowed-packages claim cannot be rated 🟢 PASS.

---

## 5. Compliance Review against `docs/requirements/audit.md` & `readme.md` (corrected ratings)

| Requirement Domain | Compliance Status | Corrected Evidence & Gaps |
| :--- | :---: | :--- |
| **Allowed Packages** | 🟡 **PARTIAL** | All direct deps allowed; **one disallowed indirect dep**: `github.com/danielkotsi/golangMQSDK v0.1.0`. Must be removed/amended. v1's 🟢 PASS was wrong |
| **Database & WAL** | 🟢 **PASS (runtime)** / 🟡 Gate nuance | `sqlite.go`: WAL ✓, `busy_timeout=5000` ✓, `SetMaxOpenConns(1)` ✓. **StackGate does NOT check max-conns** — only greps `.env` `DB_PRAGMA` for WAL + busy_timeout (`gate_stack.go:138-167`). `docker-compose.yml:38` DB_PRAGMA omits `_busy_timeout=5000` (`.env.example` has it) — compose env would fail the gate |
| **Authentication & Registration** | 🟡 **PARTIAL (BE)** | bcrypt cost 12 ✓ (`internal/pkg/bcrypt/encryption.go:9`, enforced by security gate). Sessions: server-side SQLite session store + cookie (`bootstrap.go:56-59`). **Correction:** registration validates Email, Password (≥8), FirstName, LastName, Nickname, DOB (≥13) only — **Avatar and AboutMe are not accepted/validated in registration at all**. v1's field list was overstated |
| **Follow & Privacy System** | 🔴 **FAIL (Stubbed)** | Confirmed exactly as described: `PrivacyStub` always-false kills private-follow approval; `NoopEventBus` kills all event flow |
| **Posts & Visibility Scopes** | 🟡 **PARTIAL** | Scopes implemented as `VisibilityPublic/Followers/Private` (values 0/1/2; API strings `public`/`followers`/`private` — "almost_private" is documentation terminology only). **Gap found by v2:** `topic/commands/create_topic.go:59-64` uploads images **without** `imgutil.ValidateImageHeader`; only comments validate image headers. Votes/comments ✓ |
| **Comments & Reactions** | 🟢 **PASS** | Comments with image-header validation, `CastCommentVote` (+1/-1), vote counts/score all present and tested |
| **Groups & Events** | 🟡 **PARTIAL** | Schema + handlers + RSVP present; connectivity check stubbed always-true; `event.created` published into no-op bus; **RSVP publishes nothing** |
| **Real-time Chat** | 🔴 **FAIL (production)** / 🟡 (codebase) | HTTP handlers ✓, WS hub + handlers exist and are registered — but only on the non-production server; production `core/server` serves no `/ws`; no follow-gating on WS handshake in either path (`infra/http/ws/handler.go:40-57` checks auth+origin only). Next.js realtime UI unbuilt |
| **Live Notifications** | 🔴 **FAIL (production)** / 🟡 (codebase) | Corrected framing: slice `internal/app/notifications/` + SSE handler + notifier + frontend `EventSource` consumer **exist** but are unreachable because production server doesn't mount them and bootstrap buses are no-ops. v1's "SSE unbuilt / slice empty" was wrong about existence, right about production reachability |
| **Docker Multi-Container** | 🔴 **FAIL** | Single `forum` image on 8080/3001 (+ golangmq broker on 5672); `frontend-next/Dockerfile` absent |
| **OAuth Delegation (Bonus)** | 🟡 **PARTIAL** | Full backend slice ✓ incl. passing contract tests; UI button integration pending |

---

## 6. Actionable Roadmap (complete drift-and-error remediation plan)

Ordered so earlier items unblock later verification.

### Phase A — Restore red-to-green (do first; everything else depends on trustworthy tests)

1. **Fix `frontend` gate failure (`S0-SD-03` residual).**
   `frontend-next/src/app/page.test.tsx` fails with `TypeError: React.act is not a function` under vitest (2 files / 4 tests). Align React + RTL versions (or switch those tests off `act`) until `cd frontend-next && bun run test` is green, restoring **14/14** gates.
2. **Fix `storecontracts/topic` legacy-path regressions (`S2-SD-08`).**
   Four failing legacy subtests: `CreateTopic()` does not set ID → cascades to Delete ("ID 0 not found"), Update, GetImagePath ("sql: no rows"). Root-cause in the legacy repo (`cmd/client/server` topics storage or fixture setup) and make the whole parity suite green.
3. **Reconcile the tracker** — apply after steps 1–2:
   - Mark `[x]`: `S0-SD-03`, `S2-SD-07`, `S5-SD-19`, `S6-SD-24`.
   - `S1-SD-05`: close `[x]` **and** update its description to record the sanctioned divergence (seeding via `db/seeds/dev_data.sql` + `make seed`, migration `000009` intentionally no-op) — or re-inline DML if strictness required.
   - `S3-SD-11`: keep `[ ]` until bus consumers deliver E2E (Phase C) — it is legitimately unit-only today.
   - Keep `S2-SD-08` unchecked unless step 2 lands; never leave `[x]` on a failing suite.

### Phase B — Compliance corrections (small, surgical)

4. **Remove the disallowed dependency.** Eliminate `github.com/danielkotsi/golangMQSDK` from `go.mod` (either replace `internal/platform/eventbus/goMQ.go`'s usage path, vendor a compliant transport, or formally amend the allowed-package rule first — pick one explicitly; don't leave an undeclared violation).
5. **Extend registration to accept & validate Avatar + AboutMe** (`internal/user/transport/register.go`, `internal/user/commands/register.go`) to satisfy the auth requirement's full field list.
6. **Add image header validation to topic uploads**: call `imgutil.ValidateImageHeader` in `internal/topic/commands/create_topic.go` (same pattern as comments).
7. **Add `_busy_timeout=5000` to `docker-compose.yml` DB_PRAGMA** so container env matches the StackGate expectation; optionally extend StackGate to assert `SetMaxOpenConns(1)` at AST level.
8. **Clean dead dev-compose mount** `./frontend-next:/app/frontend:ro` in `docker-compose.dev.yml`.

### Phase C — Wire the real thing (architectural un-stubbing)

9. **Unstub bootstrap wiring (`S6-BE-103` — note real title "Bootstrap Wiring").** Replace:
   - `follow.NoopEventBus` → real bus instance from `internal/platform/eventbus` (after Phase B.4 decision);
   - `follow.PrivacyStub` → DB-backed privacy lookup (users table already carries privacy state);
   - `groupFollowChecker` → `internal/follow` queries `AreConnected`;
   - `groupEventBus{}`, `eventEventBus{}`, `commentEventBus{}`, `topicEventBus{}` → same real bus;
   - add a missing `Publish` for RSVP decisions in `internal/event/commands/rsvp.go`.
10. **Consolidate production routing instead of duplicating.** Register in `internal/core/server/routes.go`: `/ws` backed by the **existing** `internal/infra/ws` hub and `/notifications/stream` + notification REST routes backed by the **existing** `internal/app/notifications` — do **not** wire the dead `internal/core/realtime/` package (it is duplicate unwired code; delete it or fold it in deliberately). Add follow-gating on the WS handshake. Then sunset whichever second server remains redundant (likely `internal/infra/http/server.go`), which simultaneously resolves its missing-shutdown defect.
11. **Graceful shutdown for the surviving server(s):** apply the 10 s `Shutdown` pattern everywhere and drain WS connections on shutdown (`hub.Close`, client write-deadline flush).

### Phase D — QA coverage build-out

12. **Contract tests:** add migration-contract suites for `internal/comment/store/` (`S3-SD-12`) and `internal/chat/store/` (`S5-SD-18`) following the established `storecontracts/user` + `storecontracts/topic` pattern.
13. **Playwright scaffold → real suites:** activate the already-declared `@playwright/test` dep; implement journeys for `S2-SD-10`, `S3-SD-14`, `S3-SD-15`, `S4-SD-17`, `S5-SD-20`, `S5-SD-21`, then `S6-SD-31..34` (E2E, a11y, perf, audit-compliance Playwright). Build `audit_compliance_test.go` (`S6-SD-25`) as automated assertions over this report's compliance table.
14. **Benchmarks (`S6-SD-23`):** add representative `Benchmark*` functions (auth/session, topic create/list, comment votes, chat history) fed by `make ci-bench`.
15. **Ops closure:** `/healthz` + `/readyz` on the production router (`S6-SD-27`); `frontend-next/Dockerfile` + two-service compose (`S6-SD-26`); docker smoke script in `scripts/` (`S6-SD-30`); 12-factor env keys replacing `SERVER_PORT`/`DB_PATH` (`S6-SD-29`).

---

## 7. Corrections Ledger (v1 → v2)

| # | v1 Claim | Verdict | Ground Truth |
| :--- | :--- | :---: | :--- |
| 1 | "16 SD-QA tickets" | ❌ False | **34** tickets (tracker); matrix internally inconsistent too (collapsed S6-SD-31..34 into one row) |
| 2 | Gates "14/14 PASS" | ❌ False | **13/14**; `frontend` gate fails (`React.act is not a function`) — reproduced twice |
| 3 | "Unit/store tests pass" (`S6-SD-22` note) | ❌ False | `go test ./internal/storecontracts/...` fails on `topic` (4 legacy subtests) |
| 4 | `S2-SD-08` "Done / Synchronized / Passed" | ❌ False / Missed | Suite **currently fails**; tracker `[x]` is inverse drift |
| 5 | "SSE stream is unbuilt"; "notification slice empty" | ❌ Misleading | SSE + notifier + `internal/app/notifications/` exist and are wired on `infra/http/server.go:387`; production server just doesn't mount them |
| 6 | "/ws endpoint is not registered" (unqualified) | ⚠️ Imprecise | True for production `core/server`; false for the codebase (`infra/http/server.go:428`); report never mentioned the second server |
| 7 | Roadmap: wire `internal/core/realtime/` | ❌ Wrong target | That package is dead code; the wired hub is `internal/infra/ws` |
| 8 | Allowed Packages 🟢 PASS | ❌ False | Disallowed indirect dep `danielkotsi/golangMQSDK v0.1.0` present |
| 9 | Registration validates Avatar + AboutMe | ❌ False | Fields absent from register command/validation entirely |
| 10 | SQLite settings "verified by StackGate" | ⚠️ Overstated | StackGate checks `.env` pragmas only; not max-conns, not source; compose env would actually fail the pragma check |
| 11 | Drift limited to exactly 4 tickets | ⚠️ Incomplete | Also soft drift: `S1-SD-05` (diverged implementation), `S3-SD-11` (unit-only); plus inverse drift on `S2-SD-08` |
| 12 | Comment/chat "zero tests" (implied totally untested) | ⚠️ Nuance | Comment has 278-line store unit suite (passes); only contract parity missing. Chat truly has zero tests (449-line file) |
| 13 | Health checks flatly "Not Done" | ⚠️ Narrowly fair | `/healthz`+`/readyz` genuinely absent; context omitted: `GET /api/v1/health` exists on both servers |
| 14 | Line counts 458/259 | ⚠️ ±1 | Measured 457/258/449 (chat exact) |
| 15 | `S6-BE-103` titled "Unstub Bootstrap Wiring" | ⚠️ Embellished | Tracker title is "Bootstrap Wiring" (ID correct) |
| 16 | Trackers/titles, migrations, stubs, ports, env keys, benchmarks, mocks/MSW, scripts dir, bcrypt-12, OAuth slice | ✅ Accurate | Independently re-verified |

---

*End of grounded v2 report.*
