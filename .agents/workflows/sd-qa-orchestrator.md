---
name: sd-qa-orchestrator
description: Production-grade autonomous multi-agent orchestrator loop for executing unblocked SD-QA tickets (Pre-Flight → Discovery w/ Session Guard → User Grill Session → Research → TDD Implementation → Fail-Fast Gatekeeper → Two-Axis Review → Idempotent PR & Publish → Doc Drift Reconciliation), with retry budgets, convergence-based circuit breakers, and PR-failure halting.
---

# SD-QA Autonomous Multi-Agent Orchestrator Workflow

This workflow orchestrates the end-to-end execution of **SD-QA track tickets** across the repository using modern **Loop Engineering**, **Adversarial Multi-Agent Validation**, and **Agentic CI/CD Orchestration** best practices.

It features:
- **Outer-Loop Governance**: Continuous discovery of next unblocked tickets, dependency DAG resolution, circuit breakers, and automated rollback/quarantine protocols.
- **Pre-Implementation Alignment (Shift-Left)**: Interactive user grill sessions clarifying edge cases, schema constraints, and tradeoffs before coding.
- **Filesystem-First Durable Memory**: Ephemeral subagent contexts with durable disk handoffs (`.agents/scratch/`) and post-flight archival to prevent context bloat and hallucination cascades.
- **Fail-Fast Layered Evaluation**: Two-stage verification cascade (Deterministic 14-gate gatekeeper $\to$ Semantic Two-Axis review) with structured defect payloads.
- **Idempotent CI/CD Publishing**: Re-entrant Gitea PR creation, automated evidence generation, slice-aware reviewer assignment, and atomic documentation drift reconciliation.

---

## 🧭 Orchestration Architecture

```mermaid
flowchart TD
    Init["Phase 0: Pre-Flight, Allowlist & Open PR Integration<br>(Pull open PRs into ordered base)"] --> Discovery["Phase 1: Discover Next Unblocked SD-QA Ticket<br>(ticket-tracker.md + durable session-state.md guard)"]
    
    Discovery --> CheckQueue{"Unblocked Ticket Found?"}
    CheckQueue -- No / All Done --> Done(["All SD-QA Work Completed 🎉"])
    
    CheckQueue -- Yes --> Branch["Phase 2: Provision Branch from Current Base<br><code>&lt;username&gt;/&lt;ticket&gt;-&lt;detail&gt;</code>"]
    Branch --> SubGrill["Phase 3: Run USER GRILL SESSION Subagent<br>(Clarify Ambiguity, Edge Cases & Decisions)"]
    SubGrill --> SubResearch["Phase 4: Spawn RESEARCH Subagent<br>(Spec + Codebase Context + TDD Plan)"]
    SubResearch --> SubImpl["Phase 5: Spawn IMPLEMENT Subagent<br>(TDD Vertical Red→Green→Refactor + Surgical Commits)"]
    
    SubImpl --> Gatekeeper["Phase 6A: Fail-Fast Deterministic Gatekeeper<br>(timeout 5m make gates, fail→defect payload, skip Review)"]
    Gatekeeper -- "Gate Fails (GateViolation)" --> GenDefectA["Write Structured Defect Payload<br><code>.agents/scratch/defects-&lt;id&gt;-iterN.md</code><br>(via parse-gate-defects.mjs + schema)"]
    
    Gatekeeper -- "Overall PASS (14 gates, SKIPs allowed)" --> SubReview["Phase 6B: Spawn ADVERSARIAL REVIEW Subagent<br>(Two-Axis: Semantic Standards vs Spec, bounded diff)"]
    
    SubReview --> ReviewVerdict{"Review Passed?"}
    ReviewVerdict -- "FAIL (Defects Found, Evidence+Repro)" --> GenDefectB["Write Structured Defect Payload<br><code>.agents/scratch/defects-&lt;id&gt;-iterN.md</code><br>(schema-validated, with CommandOutput)"]
    
    GenDefectA & GenDefectB --> CheckCircuit{"Iteration &lt;= 3? AND Converging?<br>(±5 lines, count ↓)"}
    CheckCircuit -- "Yes (Retry Budget)" --> Route{"Defect Failure Type?"}
    Route -- "StandardsViolation /<br>ConcurrencyRisk /<br>GateViolation" --> SubImpl
    Route -- "SpecOmission /<br>SecurityDefect" --> SubResearch
    CheckCircuit -- "No (Circuit Tripped) or Non-Converging" --> Rollback["Phase 6C: Quarantine Branch & Clean Workspace<br>(Flag Blocked, Preserve Archive, Scoped Clean Only)"]
    Rollback --> Discovery
    
    ReviewVerdict -- "PASS" --> Publish["Phase 7: Push & Create PR via 'tea'<br>(Embed Gate Evidence & Assign Reviewers, Fail-Stop)"]
    Publish --> UpdateTracker["Phase 8: Atomic Documentation & Tracker Sync<br>(Commit & Push on Feature Branch, Retain Base for Next Ticket)"]
    UpdateTracker --> Discovery
```

**Subagent Tool Contract**: `invoke_subagent` TypeNames map to capability classes. `TypeName: research` spawns a **read-only/exploration** subagent — it may read the whole repository but its only write surface is `.agents/scratch/` artifacts (no source edits, no commits). `TypeName: self` spawns a **full-capability implementation** subagent with the same tool surface as the Orchestrator (edit files, run commands, commit) and is reserved for phases that mutate the repo (Phase 5 Implementation).

---

## 🛠️ Execution Phases

### Phase 0: Pre-Flight, Allowlist & Workspace Check
*Run once at the start of the orchestration session.*

1. **Resolve Gitea Dev Username** — do NOT parse `~/.config/tea/config.yml` (its `logins:` structure is nested and may change between `tea` versions); resolve via the `tea` CLI instead:
   ```bash
   # `tea whoami` takes NO --output flag (verified: "flag provided but not
   # defined: -output"). It prints a multi-line record whose first heading
   # line is `  # <username>`, so parse the username from that heading only.
   # Anything still empty is a hard pre-flight failure.
   GITEA_USER=$(tea whoami 2>/dev/null | awk '/^ *#/{print $2; exit}')
   if [ -z "${GITEA_USER}" ]; then
     echo "ERROR: could not resolve Gitea username via 'tea whoami'." >&2
     exit 1
   fi
   ```
2. **Verify Against Allowlist**:
   Ensure `$GITEA_USER` is strictly in `[epapamic, ekaramet, dkotsi, geoikonomou, smichail]`. If not, halt with an error.
3. **Calculate Reviewer Set** (the 4 other developers — allowlist of 5 minus the PR author):
   ```bash
   ALL_DEVS="epapamic,ekaramet,dkotsi,geoikonomou,smichail"
   OTHER_DEVS=$(echo "$ALL_DEVS" | tr ',' '\n' | grep -v "^${GITEA_USER}$" | tr '\n' ',' | sed 's/,$//')
   ```
   *Note*: the reviewer set always excludes the PR author (5 devs − 1 = 4 reviewers).
4. **Assemble Cumulative Base from Open PRs** (pull `main` then fetch & integrate all active open PRs in order):
   ```bash
   # Update main
   for i in 1 2 3; do git checkout main && git pull origin main && break || { echo "retry $i/3..."; sleep $((2**i)); }; done

   # Discover open PRs and pull/merge them into the local base in creation/index order
   # so subsequent tickets have access to all prerequisite vertical slices, schemas, and test suites.
   OPEN_PR_BRANCHES=$(tea pulls list --fields index,head --state open --output simple 2>/dev/null | sort -n -k1 | awk '{print $2}')
   for pr_branch in ${OPEN_PR_BRANCHES}; do
     if [ -n "${pr_branch}" ] && [ "${pr_branch}" != "main" ]; then
       echo "Integrating open PR branch: ${pr_branch}"
       git fetch origin "${pr_branch}:${pr_branch}" 2>/dev/null || git fetch origin "${pr_branch}"
       git merge "origin/${pr_branch}" --no-edit 2>/dev/null || {
         echo "Note: merge conflict integrating ${pr_branch}, aborting merge and continuing with current HEAD"
         git merge --abort 2>/dev/null || true
       }
     fi
   done
   ```

---

### Phase 1: Discover Next Unblocked SD-QA Ticket
The Orchestrator inspects `docs/sprints/ticket-tracker.md` to identify the next ticket meeting all criteria:
1. **Ticket Pattern**: Matches `**SX-SD-YY:**` where status is unchecked `[ ]`.
2. **Dependency Check**:
   - Check declared dependencies in `docs/sprints/sprint-X.md`.
   - Confirm prerequisite slices/code exist (e.g. backend slices compiled for contract/integration tests, legacy code cleanups completed for 12-factor config).
   - If a ticket requires Playwright and Playwright is unconfigured, prioritize the Playwright setup ticket (`S6-SD-31`) first before journey tickets.
3. **Selection**: Select the highest priority unblocked ticket and extract its `TICKET_ID`, `TITLE`, and sprint context.
4. **Session Termination Guard** (outer-loop safety): the Orchestrator maintains durable `.agents/state/session-state.md` (OUTSIDE `.agents/scratch/`) listing every `TICKET_ID` attempted this session — append the ID at selection time. Create it once at session start:
   ```bash
   mkdir -p .agents/state/ && touch .agents/state/session-state.md
   ```
   - Skip any candidate ticket already present in the attempted set (prevents infinite rediscovery when tracker sync failed).
   - If **all** remaining unblocked tickets are already in the attempted set, end the session gracefully with a per-ticket outcome summary instead of looping.

---

### Phase 2: Provision Feature Branch from Current Base (Idempotent)
Create and switch to a branch conforming to `internal/gates/gate_branch.go`, branching off the current cumulative working base:
```bash
BRANCH_NAME="${GITEA_USER}/${TICKET_ID}-${DETAIL}"

# Idempotency check: checkout existing or create new from current base
if git show-ref --verify --quiet "refs/heads/${BRANCH_NAME}"; then
  git checkout "${BRANCH_NAME}"
  # Stale-local-branch sync: fast-forward a leftover local branch to origin.
  # Non-fatal (|| true): a missing remote branch must not block provisioning.
  git pull --ff-only origin "${BRANCH_NAME}" 2>/dev/null || true
else
  # Base the new ticket branch directly on the current branch (or cumulative open PR base)
  # to retain all unmerged prerequisite slices, test suites, and schema migrations.
  CURRENT_REF=$(git rev-parse --abbrev-ref HEAD)
  git checkout -b "${BRANCH_NAME}" "${CURRENT_REF}"
fi
```
*Regex Rule*: `^(epapamic|ekaramet|dkotsi|geoikonomou|smichail)/(S[0-9]+-[A-Z]+-[0-9]+|[0-9]+)-[a-z0-9-]{2,}$`

---

### Phase 3: Run User Grill Session (Shift-Left Spec Alignment)
Before writing code or finalizing implementation details, run an interactive **Grill Session** with the user to resolve all ambiguities, edge cases, tradeoffs, and design decisions.

* **Tool**: `invoke_subagent`
  * `TypeName`: `research` (or direct interactive interview)
  * `Role`: `Grill Session Lead - ${TICKET_ID}`
  * `Prompt`:
```markdown
You are the GRILL SESSION Subagent for ticket: {{TICKET_ID}} - {{TICKET_TITLE}}.
Your goal is to interview the user relentlessly to eliminate ambiguity, stress-test the design, and resolve decisions before implementation begins.

### Grilling Instructions:
1. Read the ticket definition in `docs/sprints/sprint-X.md` for `{{TICKET_ID}}` and review `docs/requirements/audit.md`.
2. Identify:
   - Underspecified requirements or edge cases.
   - Database schema, concurrency, or API payload implications.
   - Architectural tradeoffs (e.g. synchronous vs async, error status codes, event routing keys).
3. If a question can be answered by exploring the codebase, explore the codebase instead of asking.
4. For every question you ask the user:
   - State the issue clearly.
   - Provide your concrete recommended answer / default choice.
   - Walk down each branch of the decision tree one by one.
5. Capture user responses and crystallize decisions in `.agents/scratch/grill-{{TICKET_ID}}.md`.
```

---

### Phase 4: Spawn Research Subagent (Spec & TDD Plan)
Spawn a research subagent to translate the sprint spec and grill decisions into a concrete TDD execution plan:

* **Tool**: `invoke_subagent`
  * `TypeName`: `research`
  * `Role`: `Research Subagent - ${TICKET_ID}`
  * `Prompt`:
```markdown
You are the RESEARCH Subagent for ticket: {{TICKET_ID}} - {{TICKET_TITLE}}.
Your goal is to inspect the codebase, incorporate user decisions from `.agents/scratch/grill-{{TICKET_ID}}.md`, and produce a detailed TDD plan.

### Tasks:
0. If this is a re-plan iteration (defect payload exists for this `{{TICKET_ID}}`), read the latest `.agents/scratch/defects-{{TICKET_ID}}-iter*.md` and the prior `research-{{TICKET_ID}}.md`; diagnose why the spec/standard was missed before re-planning.
1. Inspect target files, structs, and interfaces in `internal/`, `cmd/`, `test/`, or `scripts/`.
2. Ensure compliance with `.agents/rules/conventions.md` (D1-D6 vertical slice boundaries, SQLite rules, OWASP security rules).
3. Specify exact files to `[NEW]` (create) or `[MODIFY]`.
4. Define the TDD test matrix as an **ordered list of vertical slices** (NOT a bulk batch) — each entry is one behavior:
   - **RED**: ONE failing test and assertion to write first (run `go test -race ./...` — must fail; capture output).
   - **GREEN**: Minimal implementation for that ONE test (run — must pass).
   - **REFACTOR**: Cleanup only after GREEN.

Save output to `.agents/scratch/research-{{TICKET_ID}}.md`.
```

---

### Phase 5: Spawn Implementation Subagent (TDD & Surgical Edits)
Spawn an implementation subagent to execute the planned changes:

* **Tool**: `invoke_subagent`
  * `TypeName`: `self`
  * `Role`: `Implementation Subagent - ${TICKET_ID}`
  * `Prompt`:
```markdown
You are the IMPLEMENTATION Subagent for ticket: {{TICKET_ID}} - {{TICKET_TITLE}} on branch `{{BRANCH_NAME}}`.
Your goal is to implement the changes according to `.agents/scratch/research-{{TICKET_ID}}.md` following strict TDD, Karpathy guidelines, and repository coding standards.

### Input Artifacts:
- Plan: `.agents/scratch/research-{{TICKET_ID}}.md`
- Decisions: `.agents/scratch/grill-{{TICKET_ID}}.md`
- If this is a fix iteration (N > 1), read the latest defect report: `.agents/scratch/defects-{{TICKET_ID}}-iter{{ITERATION}}.md`

### Mandatory Rules & Budgets:
1. Strict TDD — **vertical tracer bullet** (.agents/skills/tdd/SKILL.md:18-41,62-81 — never bulk/horizontal):
   - For EACH behavior in the matrix, do RED → GREEN → commit before the next behavior; never batch RED across multiple behaviors; never REFACTOR while RED.
   - Step 1 (RED): Write **ONE** failing test in `*_test.go`. Run `go test -race ./...` — must fail (capture failure output as evidence).
   - Step 2 (GREEN): Write the minimum code necessary to make **that ONE test** pass (run — must pass).
   - Step 3 (REFACTOR): Clean up only after GREEN and ensure tests remain green. Commit per vertical slice (`test(scope):`/`feat(scope):` then `refactor(scope):`).
   - Commit cadence: commit per slice (RED+GREEN together or separate `test:` then `feat:`) before starting the next slice; never squash the entire ticket into a single commit.
2. Karpathy Guidelines:
   - Simplicity First: Write minimum necessary code. Nothing speculative.
   - Surgical Changes: Touch only what you must. Match existing codebase style.
   - Clean up own mess: Remove imports/variables orphaned by your changes.
3. Architecture & Security:
   - D1-D6 rules (no cross-slice transport/store imports).
   - SQLite: Parameterized queries (`?`), WAL mode, busy timeout, `SetMaxOpenConns(1)`.
   - Security: Origin checks, bcrypt >= 12, safe goroutine recovery (`defer recover()`).
4. Oscillation Tripwire: If the same compilation or test failure persists across 3 consecutive edits to the same file, stop edits, write `.agents/scratch/tripwire-{{TICKET_ID}}.md` with the failure log, and escalate to Research re-plan or trip the circuit breaker — never silently stall.
5. Commit Conventions: Commit using Conventional Commits `<type>(<scope>): <detail>` matching `gate_branch.go` (`feat|fix|test|refactor|chore|docs|...` with allowlisted scopes `tracker|qa-orchestrator|sprint|...`).

Run package tests with `go test -v -race ./...` before reporting completion.
```

---

### Phase 6: Fail-Fast Layered Evaluation & Adversarial Review

The evaluation operates as a **two-tier cascade**:

#### Phase 6A: Fail-Fast Deterministic Gatekeeper
Before consuming tokens on qualitative semantic reviews, the Orchestrator executes all deterministic repository gates. `Overall PASS` means no `FAIL` (SKIPs like `scope-drift` informational are allowed — never require literal `14/14 PASS` string):
```bash
mkdir -p .agents/scratch/ .agents/state/
timeout 300 bash -c 'PATH=$(go env GOPATH)/bin:$PATH make gates' > .agents/scratch/gate-output-{{TICKET_ID}}.txt 2>&1
GATE_STATUS=$?
# On gate failure, translate JSON report to defect payload via:
#   node scripts/parse-gate-defects.mjs .agents/scratch/gate-output-{{TICKET_ID}}.txt > .agents/scratch/defects-{{TICKET_ID}}-iter{{ITERATION}}.md
```
* **If `GATE_STATUS != 0` (Deterministic Gates Failed)**:
  1. Parse the gate failure output.
  2. Write structured defect payload to `.agents/scratch/defects-{{TICKET_ID}}-iter{{ITERATION}}.md`.
  3. Increment iteration counter and route directly back to **Phase 5 (Implementation Subagent)** without running Phase 6B.

#### Phase 6B: Semantic Two-Axis Adversarial Review
If and only if all 14 deterministic gates are 100% green, spawn the Adversarial Review Subagent:

* **Tool**: `invoke_subagent`
  * `TypeName`: `research`
  * `Role`: `Adversarial Reviewer - ${TICKET_ID}`
  * `Prompt`:
````markdown
You are the ADVERSARIAL REVIEW Subagent for ticket: {{TICKET_ID}} on branch `{{BRANCH_NAME}}`.
All 14 deterministic gates (`make gates`) have PASSED. Your goal is to conduct an adversarial semantic audit across two orthogonal axes.

### Two-Axis Semantic Audit (orthogonal — do NOT re-litigate deterministic PASS):
- **Axis 1: Semantic Standards & Architectural Compliance** — ONLY checks that deterministic gates cannot cover or that require semantic judgment. **Do NOT re-report** deterministic PASS (e.g. `D5 import violations`, `SQL concat`, `CheckOrigin`, `bcrypt cost` already gated). Focus on:
  - Concurrency subtlety: WebSocket read/write loops have `defer recover()`, tickers have stop channels, Event Bus `defer recover()` isolation (no deterministic gate for `defer recover`/ticker-stop).
  - MIME subtlety: `http.DetectContentType` on first 512 bytes with allowlist `image/jpeg|png|gif` (no deterministic gate).
  - Event Bus ID-only refs, narrow consumer interfaces, no cross-slice SQL joins (semantic correctness beyond import lint).
  - Contract semantics: route prefixes `/api/` vs `/api/v1/`, error status codes, spec tradeoffs from `grill-{{TICKET_ID}}.md`.
- **Axis 2: Spec & Requirements Fidelity**:
  - Compare **bounded diff** (`git diff -U3 --stat` + `git diff main...HEAD -- <touched-files>` capped at ~4k lines; full `main...HEAD` is unbounded and will truncate LLM context) against `docs/sprints/sprint-X.md#{{TICKET_ID}}`, `docs/requirements/audit.md`, and `.agents/scratch/grill-{{TICKET_ID}}.md`.
  - Check for scope creep, intent inversion, or missed edge cases.

### Reproduction Rigor & Citation Grounding:
- Every reported defect MUST include an **executed reproduction**: run the command/test listed in `Reproduction` BEFORE reporting the defect. **Cite evidence**: paste the `CommandOutput` excerpt and a `file:line + spec § + quote` anchor. Orchestrator SHOULD audit `defects-*.md:Reproduction` against tool-call logs and reject `VERDICT:FAIL` without evidence.
- If a defect cannot be reproduced, downgrade it to a note (observation) — never report it as a `FAIL`.
- Defect payloads MUST validate against the JSON schema at `.agents/defect-schema.json` (enum `Failure Type`, `Location` regex `^[\w/.-]+\.go:\d+(-\d+)?$`, required `Reproduction` + `Evidence`). Use `scripts/parse-gate-defects.mjs` to translate `make gates` JSON (`internal/gates/runner.go WriteJSON`) into the same schema for gate failures.

### Output Verdict:
- If all checks pass: Output `VERDICT: PASS`.
- If defects found: Output `VERDICT: FAIL` and write a structured defect payload into `.agents/scratch/defects-{{TICKET_ID}}-iter{{ITERATION}}.md` following this schema:
```markdown
### DEFECT PAYLOAD (Iteration {{ITERATION}})
- **Failure Type**: [StandardsViolation | SpecOmission | SecurityDefect | ConcurrencyRisk]
- **Location**: `file/path.go:L10-L25`
- **Observed**: [What the code currently does]
- **Expected**: [What the specification/standard requires]
- **Reproduction**: [Exact CLI command or test name]
- **Remediation**: [Exact constraint to satisfy]
```
````

#### Phase 6C: Defect Feedback Loop & Rollback Protocol
- **If Review Reports `FAIL` and `ITERATION <= 3`**:
  1. Pass `.agents/scratch/defects-{{TICKET_ID}}-iter{{ITERATION}}.md` to the appropriate subagent (per routing below).
  2. **Cross-Iteration Convergence Check** (mandatory before looping back): diff the new defect payload against previous iterations' payloads (`.agents/scratch/defects-{{TICKET_ID}}-iter*.md`). Trip immediately if ANY of:
     - The SAME defect recurs within ±5 lines (`Location` ±5 lines + same `Failure Type`) — syntactic shift of the same root cause is still non-convergence.
     - Defect count is non-decreasing (`|iterN| >= |iterN-1|`) — loop is not shrinking.
     If either fires, trip the circuit breaker regardless of iteration count.
  3. **Failure-Type Routing** (gate defects with `Failure Type=GateViolation` or unclassified → Phase 5):
     - `StandardsViolation` / `ConcurrencyRisk` → route back to **Phase 5 (Implementation)** for rework.
     - `SpecOmission` / `SecurityDefect` → route back to **Phase 4 (Research re-plan)** first (re-plan MUST ingest the defect payload per Phase 4 Task 0), then return to Phase 5.
  4. Repeat Phase 5 and Phase 6 (honoring the routing above).
- **If Circuit Breaker Trips (`ITERATION > 3`)**:
  1. Push failing branch for human triage: `git push origin "${BRANCH_NAME}"`.
  2. **Preserve defect history BEFORE any cleanup** — move this ticket's defect payloads into the durable defect archive (OUTSIDE `.agents/scratch/`, so the scoped clean below can never destroy them):
     ```bash
     mkdir -p .agents/defect-archive/
     mv .agents/scratch/defects-{{TICKET_ID}}-iter*.md .agents/defect-archive/ 2>/dev/null || true
     ```
  3. Perform a **SCOPED** workspace reset — never a workspace-wide clean. Retries on transient git failures:
     ```bash
     # ⚠️ WARNING: `git clean -fd` run workspace-wide is FORBIDDEN — it destroys
     # unrelated untracked work across the repo. Only ever clean the gitignored
     # .agents/scratch/ directory, and only when quarantining this ticket.
     # (-x is required: scratch is gitignored, so plain -fd would be a no-op.)
     # Durable .agents/state/session-state.md is OUTSIDE scratch so it survives this clean.
     for i in 1 2 3; do git checkout main && git reset --hard origin/main && break || sleep $((2**i)); done
     git clean -fdx .agents/scratch/
     ```
  4. Annotate ticket tracker: `[!] **SX-SD-YY:** (Blocked: Review gate circuit breaker tripped after 3 iterations)`.
  5. Advance to the next independent unblocked ticket in the queue.

#### Loop Budgets & Observability
- **Budget Awareness (numeric)**: every defect-fix iteration burns real tokens and wall-clock time. Enforce concrete quotas — `MAX_ITERATIONS=3`, `TIMEOUT_PER_ITERATION=15m` (wall-clock), `TIMEOUT_GATES=5m` — and trip the circuit breaker early when an iteration is unlikely to converge within budget. Wrap long steps:
  ```bash
  timeout 300 make gates 2>&1 | tee .agents/scratch/gate-output-{{TICKET_ID}}.txt
  # invoke_subagent phases SHOULD use an explicit timeout param (e.g. 10m per subagent call).
  ```
  Log per-iteration cost in the decision log (wall_ms, gate_status).
- **Decision Log**: after every loop hop (Discovery → Branch → Implement → Gate → Review → PR → Sync), append exactly one line to the durable `.agents/state/session-state.md`: `<timestamp> | <TICKET_ID> | <phase> | <outcome> | wall_ms=<ms> gate=<PASS|FAIL>` (this file is OUTSIDE `.agents/scratch/` so quarantine `git clean -fdx .agents/scratch/` can never destroy it).
- **Concurrency Guard**: if running multiple orchestrators, wrap session-state appends with `flock .agents/state/.lock` to avoid races on the same branch/tracker.

---

### Phase 7: PR & Publish (Idempotent CI/CD Publishing)
Once `make gates` Overall `PASS` (no FAIL, SKIPs allowed) and review report `PASS`:

1. **Push Branch** (never use `--force`, with retry for transient failures):
   ```bash
   for i in 1 2 3; do git push -u origin "${BRANCH_NAME}" && break || sleep $((2**i)); done
   git rev-parse --verify "refs/remotes/origin/${BRANCH_NAME}" >/dev/null 2>&1 || { echo "ERROR: push failed after retries" >&2; exit 1; }
   ```
2. **Synthesize PR Description with Evidence**:
   - Copy `.github/PULL_REQUEST_TEMPLATE.md` to `.git/PR_DESCRIPTION.md`.
   - **Size guard** — embed only the LAST 200 lines of gate output (full log stays on disk for triage):
     ```bash
     tail -n 200 .agents/scratch/gate-output-{{TICKET_ID}}.txt >> .git/PR_DESCRIPTION.md
     ```
   - Populate all checklist items (`[x]`).
3. **Open Pull Request (Idempotent)** — intent: find an open PR whose head branch is `${BRANCH_NAME}`. NOTE: `tea pulls list` has NO `--head` flag; use `--fields index,head` and filter locally with an exact match (unanchored `grep` would collide on `S1-BE-1-foo` vs `S1-BE-10-foo`):
   ```bash
   resolve_pr_index() {
     tea pulls list --fields index,head --state open --output simple 2>/dev/null \
       | awk -v b="${BRANCH_NAME}" '$2==b {print $1; exit}'
   }
   EXISTING_PR=$(resolve_pr_index)
   if [ -n "${EXISTING_PR}" ]; then
     PR_NUM="${EXISTING_PR}"
   else
     # NOTE: `tea pulls create` has NO --output flag; capture stdout for a
     # best-effort parse of the PR index only. The title scope is a display
     # label only (PR titles are not gated by commitPattern); default to the
     # `qa-orchestrator` scope from the gate_branch.go allowlist.
     if ! CREATE_OUT=$(tea pulls create \
          --title "feat(${SCOPE:-qa-orchestrator}): [${TICKET_ID}] ${TITLE}" \
          --description "$(cat .git/PR_DESCRIPTION.md)" \
          --head "${BRANCH_NAME}" \
          --base main); then
       # → Write structured defect payload to .agents/scratch/defects-{{TICKET_ID}}-iter{{ITERATION}}.md
       #   (Observed: 'tea pulls create' failed; Remediation: fix tea auth/state, re-run Phase 7).
       # → Mark ticket Blocked in docs/sprints/ticket-tracker.md.
       # → HALT the ticket as blocked; do NOT proceed to Phase 8.
       exit 1
     fi
     PR_NUM=$(printf '%s' "${CREATE_OUT}" | grep -oE '#?[0-9]+' | tr -d '#' | head -1)
     if [ -z "${PR_NUM}" ]; then
       # Creation output unparseable — recover via idempotent re-lookup.
       PR_NUM=$(resolve_pr_index)
     fi
   fi
   if [ -z "${PR_NUM}" ]; then
     # Same failure protocol as a failed create: defect payload, mark Blocked, HALT (no Phase 8).
     echo "ERROR: could not resolve PR index for ${BRANCH_NAME}." >&2
     exit 1
   fi
   ```
4. **Assign Reviewers** (fail-stop — never publish half-configured):
   ```bash
   if ! tea pulls edit --add-reviewers "${OTHER_DEVS}" "${PR_NUM}"; then
     # → Write structured defect payload, mark ticket Blocked in tracker, HALT (do NOT proceed to Phase 8).
     echo "ERROR: 'tea pulls edit --add-reviewers' failed for PR #${PR_NUM}." >&2
     exit 1
   fi
   ```

---

### Phase 8: Atomic Documentation & Tracker Sync
1. **Reconcile Living Documentation** (while still on the feature branch):
   - If HTTP routes or schemas changed: Validate and update `docs/api/<feature>.yaml`.
   - If architectural decisions were made during the grill session: Record in `docs/adr/`.
2. **Update Ticket Tracker**:
   - Edit `docs/sprints/ticket-tracker.md`, changing `[ ] **${TICKET_ID}:**` to `[x] **${TICKET_ID}:**` with PR reference `(#${PR_NUM})`.
3. **Archive Ephemeral Scratchpads**:
   ```bash
   mkdir -p .agents/scratch/archive/
   mv .agents/scratch/*-{{TICKET_ID}}*.md .agents/scratch/archive/ 2>/dev/null || true
   ```
4. **Commit & Push Docs on the Feature Branch BEFORE Switching** — atomicity rule: **never leave uncommitted changes when switching branches**. The commit type/scope `docs(tracker)` conforms to the `commitPattern` scope allowlist in `gate_branch.go`:
   ```bash
   # Scoped add: stage ONLY the reconciliation artifacts — never `git add docs/ .agents/`
   # wholesale (it would sweep unrelated dirty files into the ticket commit).
   git add docs/sprints/ticket-tracker.md
   git add docs/api/ docs/adr/ 2>/dev/null || true
   git commit -m "docs(tracker): [{{TICKET_ID}}] sync tracker and reconcile docs"
   git push origin "${BRANCH_NAME}"
   ```
5. **Retain Current Branch as Working Base for Next Ticket**:
   ```bash
   # Keep the working tree on the freshly committed & pushed feature branch.
   # The next ticket in Phase 1 & 2 will branch directly off this state (or cumulative base),
   # preserving all completed vertical slices, test suites, and schema migrations without waiting for PR merge.
   echo "Ticket {{TICKET_ID}} completed. Branch ${BRANCH_NAME} will serve as base for next ticket."
   ```
6. Loop back to **Phase 1** to discover and execute the next unblocked SD-QA ticket.

---

## 🏁 Definition of Done for SD-QA Orchestration
- [ ] Ticket is verified unblocked before starting.
- [ ] User Grill session conducted and documented in `.agents/scratch/grill-<ticket>.md`.
- [ ] TDD Red-Green-Refactor cycle executed vertical tracer bullet (ONE test → ONE impl → commit per slice, never batch RED) and committed.
- [ ] Fail-fast deterministic gatekeeper confirms Overall `PASS` (`make gates` with SKIPs allowed — `scope-drift` informational, never require `14/14` literal) and gate JSON translated via `parse-gate-defects.mjs` to typed defect payloads.
- [ ] Adversarial two-axis semantic review reports `PASS` (Axis 1 semantic-only, no re-litigation of deterministic PASS; bounded diff; every defect has `Evidence` + executed `Reproduction`; schema-validated).
- [ ] PR created idempotently via `tea` with machine evidence and team reviewers assigned.
- [ ] Documentation, ADRs, and `docs/sprints/ticket-tracker.md` atomically updated and synced (docs committed & pushed on the feature branch before branching to the next ticket).
- [ ] Ephemeral scratchpad files archived cleanly.
- [ ] Session termination guard honored: durable `.agents/state/session-state.md` (OUTSIDE `.agents/scratch/`) tracks attempted tickets + the per-hop decision log, and already-attempted tickets are skipped in Phase 1; decision log survives quarantine clean.
- [ ] Cross-iteration defect convergence check performed: no recurring defect with the same `Location` ±5 lines + same `Failure Type`, and defect count non-increasing (trip if `|iterN| >= |iterN-1|`).
- [ ] Workspace cleanup was scoped (`git clean -fdx .agents/scratch/` only, no workspace-wide clean, state file durable) and defect history was moved to `.agents/defect-archive/` BEFORE any cleanup.
- [ ] PR publish errors handled: any `tea pulls create` / `tea pulls edit` failure wrote a structured defect payload and halted the ticket as blocked (never proceeded to Phase 8).
