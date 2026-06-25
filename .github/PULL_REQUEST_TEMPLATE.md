# 🚀 PR: [Ticket ID] — [Brief Title]

> **Ticket** `SX-YY-NN` · **Sprint** `N` · **Branch** `[owner]/<type>-<detail>`
> Resolves [Ticket Details](docs/sprints/sprint-[N].md#SX-YY-NN)

---

## 📝 Description

### 🔄 What Changed

- **Scope**: [Brief description of the work done]
- **Files**: [Key paths changed]

### 🎯 Why

- **Problem**: [What problem this solves]
- **Impact**: [How this affects the rest of the system]

---

## 🧪 Verification & Audit

### ✅ Verification (`make gates`)

- [ ] **All Gates**: `make gates` — runs unified verification CLI (`cmd/gates/main.go --all`) covering format, lint, test, security, architecture, and frontend checks

### 📋 Feature Traceability

| Slice           | Layer Affected                                    | Status | Evidence |
| :-------------- | :------------------------------------------------ | :----- | :------- |
| `user/`         | Entity / Command / Query / Transport / Store      |        |          |
| `follow/`       | Entity / Command / Query / Transport / Store      |        |          |
| `topic/`        | Entity / Command / Query / Transport / Store      |        |          |
| `comment/`      | Entity / Command / Query / Transport / Store      |        |          |
| `group/`        | Entity / Command / Query / Transport / Store / WS |        |          |
| `event/`        | Entity / Command / Query / Transport / Store      |        |          |
| `chat/`         | Entity / Command / Query / Transport / Store / WS |        |          |
| `notification/` | Entity / Command / Query / Transport / Store      |        |          |
| `oauth/`        | Entity / Command / Query / Transport / Store      |        |          |
| `core/`         | Session / Realtime / Middleware / Server          |        |          |
| `platform/`     | Database / EventBus / Cache                       |        |          |

---

## ✅ PR Gate Checklist

### 📋 Required Checks

- [ ] **Standards**: Reviewed [AGENTS.md](AGENTS.md) and [conventions.md](.agents/rules/conventions.md).
- [ ] **Policy Compliance**: Ran `make gates` locally; all pass.
- [ ] **Sprint Scope**: Work matches declared sprint ticket(s); no scope creep.
- [ ] **Branching**: Branch name follows `<owner>/<type>-<detail>` convention.
- [ ] **Conventional Commit**: Commits use Conventional Commits format (e.g. `feat(user): add login handler`).
- [ ] **No Dead Code**: No unused imports, variables, or functions from your changes.
- [ ] **Integration Test Coverage**: New commands/queries have corresponding unit/integration tests.

### 🏗️ Architecture — D1–D5 Compliance

- [ ] **D1 Layout**: Feature follows `internal/<feature>/` with `<feature>.go`, `commands/`, `queries/`, `transport/`, `store/`.
- [ ] **D2 Interface Strategy**: Within-slice uses full `Repository`; cross-slice uses narrow consumer-defined interfaces.
- [ ] **D3 Cross-Slice**: ID-only refs (no embedded entities); sync via narrow interfaces; side-effects via Event Bus.
- [ ] **D4 DB Factory**: Stores accept `platform/database.DB`, not `*sql.DB`.
- [ ] **D5 Boundary Rules**: No outward imports from `<feature>.go`/`commands/`/`queries/` to `transport/` or `store/`.
- [ ] **D6 Acyclic Graph**: No circular imports; `notification` never imported by other features.
- [ ] **Safe Sinks**: Untrusted content uses `textContent` or explicit attribute APIs.
- [ ] **DB Migrations**: Named `00000X_name.up.sql` / `00000X_name.down.sql` (if applicable).
- [ ] **Dependencies**: Checked `go.mod` / `package.json` and lockfile impact.

### 🔒 Security

- [ ] **Params**: SQL uses `?` placeholders; ORDER BY whitelisted to `ASC`/`DESC`.
- [ ] **MIME**: Image upload validated via `http.DetectContentType` (magic bytes), not Content-Type header.
- [ ] **WebSocket**: `CheckOrigin` validated against configured origins (not unconditional `true`).
- [ ] **bcrypt**: Password hashing with cost factor ≥ 12.
- [ ] **Session**: Cookies use `HttpOnly` + `Secure` + `SameSite=Lax`.
- [ ] **Goroutines**: WS read/write pumps have `defer recover()`; tickers have `stop chan struct{}`.

---

## 🛡️ Security & Architecture Notes

- **Security**: [Notes on trust boundaries or potential sinks]
- **Architecture**: [Notes on system interactions, Strangler Fig migration status, or dependency changes]
- **Risks**: [Potential regressions or performance considerations]

---

## 🗄️ Database Migrations

- `00000X_name.up.sql`
- `00000X_name.down.sql`

---

## 🏁 Definition of Done

- [ ] D1–D5 boundary rules followed
- [ ] Concurrency & SQLite rules followed (`SetMaxOpenConns(1)`, WAL, busy timeout)
- [ ] All gates passing (`make gates`)
- [ ] Branch name & commit convention correct
- [ ] Strangler Fig: contract tests pass for both old and new slices before swapping routes (if migrating)

---

<details>
<summary>📖 <b>Local Command Reference</b> (Click to expand)</summary>

| Command          | Purpose                                                 |
| :--------------- | :------------------------------------------------------ |
| **`make gates`** | **Run all 14 verification gates (same as CI pipeline)** |

**What `make gates` checks (14 gates):**

| #   | Gate             | What it checks                                                                             |
| :-- | :--------------- | :----------------------------------------------------------------------------------------- |
| 1   | `stack`          | Go version, module config, SQLite WAL/busy_timeout, frontend scaffold, platform dirs       |
| 2   | `branch`         | Branch name matches `<user>/<ticket-ID>-<detail>`; commits follow Conventional Commits     |
| 3   | `format`         | Go code formatting via gofumpt + goimports                                                 |
| 4   | `lint`           | golangci-lint static analysis + file line-length limit (≤400)                              |
| 5   | `go-test`        | `go test -race <new_pkgs>` — backend tests with race detector                              |
| 6   | `coverage-delta` | Coverage delta against base branch (prevents regression)                                   |
| 7   | `d1-layout`      | Vertical slice structure: each feature has `commands/`, `queries/`, `transport/`, `store/` |
| 8   | `d5-boundaries`  | No forbidden imports between layers (depguard or AST fallback)                             |
| 9   | `d6-dag`         | Acyclic dependency graph (go-arch-lint or DFS cycle detection)                             |
| 10  | `tdd`            | Every `commands/` dir with .go files has matching `*_test.go`                              |
| 11  | `migrations`     | DB migration up/down pairs are matched; SQL uses `;` not `:` delimiters                    |
| 12  | `security`       | gosec vuln scan + AST checks: bcrypt cost ≥12, SQL `?` placeholders, WS `CheckOrigin`      |
| 13  | `scope-drift`    | Reports count/names of changed files vs base branch (advisory)                             |
| 14  | `frontend`       | `bun run lint` + `format:check` + `tsc --noEmit` + `bun run test` (skipped if no FE)       |

</details>
