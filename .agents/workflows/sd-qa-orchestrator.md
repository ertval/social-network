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
    Init["Phase 0: Pre-Flight, Allowlist & Workspace Check"] --> Discovery["Phase 1: Discover Next Unblocked SD-QA Ticket<br>(docs/sprints/ticket-tracker.md)"]
    
    Discovery --> CheckQueue{"Unblocked Ticket Found?"}
    CheckQueue -- No / All Done --> Done(["All SD-QA Work Completed 🎉"])
    
    CheckQueue -- Yes --> Branch["Phase 2: Provision Branch (Idempotent)<br><code>&lt;username&gt;/&lt;ticket&gt;-&lt;detail&gt;</code>"]
    Branch --> SubGrill["Phase 3: Run USER GRILL SESSION Subagent<br>(Clarify Ambiguity, Edge Cases & Decisions)"]
    SubGrill --> SubResearch["Phase 4: Spawn RESEARCH Subagent<br>(Spec + Codebase Context + TDD Plan)"]
    SubResearch --> SubImpl["Phase 5: Spawn IMPLEMENT Subagent<br>(TDD Red-Green + Surgical Changes + Commits)"]
    
    SubImpl --> Gatekeeper["Phase 6A: Fail-Fast Deterministic Gatekeeper<br>(PATH... make gates: 14/14 checks)"]
    Gatekeeper -- "Gate Fails" --> GenDefectA["Write Structured Defect Payload<br><code>.agents/scratch/defects-&lt;id&gt;-iterN.md</code>"]
    
    Gatekeeper -- "14/14 Gates PASS" --> SubReview["Phase 6B: Spawn ADVERSARIAL REVIEW Subagent<br>(Two-Axis: Standards vs Spec Compliance)"]
    
    SubReview --> ReviewVerdict{"Review Passed?"}
    ReviewVerdict -- "FAIL (Defects Found)" --> GenDefectB["Write Structured Defect Payload<br><code>.agents/scratch/defects-&lt;id&gt;-iterN.md</code>"]
    
    GenDefectA & GenDefectB --> CheckCircuit{"Iteration &lt;= 3? AND Converging?"}
    CheckCircuit -- "Yes (Retry Budget)" --> Route{"Defect Failure Type?"}
    Route -- "StandardsViolation /<br>ConcurrencyRisk" --> SubImpl
    Route -- "SpecOmission /<br>SecurityDefect" --> SubResearch
    CheckCircuit -- "No (Circuit Tripped) or Non-Converging" --> Rollback["Phase 6C: Quarantine Branch & Clean Workspace<br>(Flag Ticket Blocked in Tracker)"]
    Rollback --> Discovery
    
    ReviewVerdict -- "PASS" --> Publish["Phase 7: Push & Create PR via 'tea'<br>(Embed Gate Evidence & Assign Reviewers)"]
    Publish --> UpdateTracker["Phase 8: Atomic Documentation & Tracker Sync<br>(ticket-tracker.md, OpenAPI, Archive Scratch)"]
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
4. **Ensure Clean Base on `main`**:
   ```bash
   git checkout main && git pull origin main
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
4. **Session Termination Guard** (outer-loop safety): the Orchestrator maintains `.agents/scratch/session-state.md` listing every `TICKET_ID` attempted this session — append the ID at selection time.
   - Skip any candidate ticket already present in the attempted set (prevents infinite rediscovery when tracker sync failed).
   - If **all** remaining unblocked tickets are already in the attempted set, end the session gracefully with a per-ticket outcome summary instead of looping.

---

### Phase 2: Provision Feature Branch (Idempotent)
Create and switch to a branch conforming to `internal/gates/gate_branch.go`:
```bash
BRANCH_NAME="${GITEA_USER}/${TICKET_ID}-${DETAIL}"

# Idempotency check: checkout existing or create new
if git show-ref --verify --quiet "refs/heads/${BRANCH_NAME}"; then
  git checkout "${BRANCH_NAME}"
  # Stale-local-branch sync: fast-forward a leftover local branch to origin.
  # Non-fatal (|| true): a missing remote branch must not block provisioning.
  git pull --ff-only origin "${BRANCH_NAME}" 2>/dev/null || true
else
  git checkout -b "${BRANCH_NAME}" main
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
1. Inspect target files, structs, and interfaces in `internal/`, `cmd/`, `test/`, or `scripts/`.
2. Ensure compliance with `.agents/rules/conventions.md` (D1-D6 vertical slice boundaries, SQLite rules, OWASP security rules).
3. Specify exact files to `[NEW]` (create) or `[MODIFY]`.
4. Define the TDD test matrix:
   - **RED**: Exact test cases and assertions to write first.
   - **GREEN**: Minimal implementation logic.
   - **REFACTOR**: Code cleanup and boundary verification.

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
1. Strict TDD (.agents/skills/tdd/SKILL.md):
   - Step 1 (RED): Write failing tests in `*_test.go`. Run them to confirm they fail.
   - Step 2 (GREEN): Write the minimum code necessary to make the tests pass.
   - Step 3 (REFACTOR): Clean up and ensure tests remain green.
2. Karpathy Guidelines:
   - Simplicity First: Write minimum necessary code. Nothing speculative.
   - Surgical Changes: Touch only what you must. Match existing codebase style.
   - Clean up own mess: Remove imports/variables orphaned by your changes.
3. Architecture & Security:
   - D1-D6 rules (no cross-slice transport/store imports).
   - SQLite: Parameterized queries (`?`), WAL mode, busy timeout, `SetMaxOpenConns(1)`.
   - Security: Origin checks, bcrypt >= 12, safe goroutine recovery (`defer recover()`).
4. Oscillation Tripwire: If the same compilation or test failure persists across 3 consecutive edits to the same file, stop and re-evaluate from first principles.
5. Commit Conventions: Commit using Conventional Commits `<type>(<scope>): <detail>` matching `gate_branch.go`.

Run package tests with `go test -v -race ./...` before reporting completion.
```

---

### Phase 6: Fail-Fast Layered Evaluation & Adversarial Review

The evaluation operates as a **two-tier cascade**:

#### Phase 6A: Fail-Fast Deterministic Gatekeeper
Before consuming tokens on qualitative semantic reviews, the Orchestrator executes all deterministic repository gates:
```bash
mkdir -p .agents/scratch/
PATH=$(go env GOPATH)/bin:$PATH make gates > .agents/scratch/gate-output-{{TICKET_ID}}.txt 2>&1
GATE_STATUS=$?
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

### Two-Axis Semantic Audit:
- **Axis 1: Standards & Architectural Compliance**:
  - D1-D6 boundary rules (no cross-slice transport/store imports).
  - Concurrency safety: WebSocket read/write loops have `defer recover()`, tickers have stop channels.
  - Security: Parameterized SQL, MIME validation (`http.DetectContentType`), origin check, bcrypt cost >= 12.
- **Axis 2: Spec & Requirements Fidelity**:
  - Compare `git diff main...HEAD` against `docs/sprints/sprint-X.md#{{TICKET_ID}}`, `docs/requirements/audit.md`, and `.agents/scratch/grill-{{TICKET_ID}}.md`.
  - Check for scope creep, intent inversion, or missed edge cases.

### Reproduction Rigor:
- Every reported defect MUST include an **executed reproduction**: run the command/test listed in `Reproduction` BEFORE reporting the defect.
- If a defect cannot be reproduced, downgrade it to a note (observation) — never report it as a `FAIL`.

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
  1. Pass `.agents/scratch/defects-{{TICKET_ID}}-iter{{ITERATION}}.md` to the **Implementation Subagent**.
  2. **Cross-Iteration Convergence Check** (mandatory before looping back): diff the new defect payload against previous iterations' payloads (`.agents/scratch/defects-{{TICKET_ID}}-iter*.md`). If the SAME defect (same `Location` + same `Failure Type`) recurs, trip the circuit breaker immediately regardless of iteration count — the loop is not converging.
  3. **Failure-Type Routing**:
     - `StandardsViolation` / `ConcurrencyRisk` → route back to **Phase 5 (Implementation)** for rework.
     - `SpecOmission` / `SecurityDefect` → route back to **Phase 4 (Research re-plan)** first, then return to Phase 5.
  4. Repeat Phase 5 and Phase 6 (honoring the routing above).
- **If Circuit Breaker Trips (`ITERATION > 3`)**:
  1. Push failing branch for human triage: `git push origin "${BRANCH_NAME}"`.
  2. **Preserve defect history BEFORE any cleanup** — move this ticket's defect payloads into the durable defect archive (OUTSIDE `.agents/scratch/`, so the scoped clean below can never destroy them):
     ```bash
     mkdir -p .agents/defect-archive/
     mv .agents/scratch/defects-{{TICKET_ID}}-iter*.md .agents/defect-archive/ 2>/dev/null || true
     ```
  3. Perform a **SCOPED** workspace reset — never a workspace-wide clean:
     ```bash
     # ⚠️ WARNING: `git clean -fd` run workspace-wide is FORBIDDEN — it destroys
     # unrelated untracked work across the repo. Only ever clean the gitignored
     # .agents/scratch/ directory, and only when quarantining this ticket.
     # (-x is required: scratch is gitignored, so plain -fd would be a no-op.)
     git checkout main && git reset --hard origin/main
     git clean -fdx .agents/scratch/
     ```
  4. Annotate ticket tracker: `[!] **SX-SD-YY:** (Blocked: Review gate circuit breaker tripped after 3 iterations)`.
  5. Advance to the next independent unblocked ticket in the queue.

#### Loop Budgets & Observability
- **Budget Awareness**: every defect-fix iteration burns real tokens and wall-clock time; track per-iteration cost against the session budget and trip the circuit breaker early when an iteration is unlikely to converge within budget.
- **Decision Log**: after every loop hop (Discovery → Branch → Implement → Gate → Review → PR → Sync), append exactly one line to `.agents/scratch/session-state.md`: `<timestamp> | <TICKET_ID> | <phase> | <outcome>`.

---

### Phase 7: PR & Publish (Idempotent CI/CD Publishing)
Once `make gates` (14/14) and review report `PASS`:

1. **Push Branch** (never use `--force`):
   ```bash
   git push -u origin "${BRANCH_NAME}"
   ```
2. **Synthesize PR Description with Evidence**:
   - Copy `.github/PULL_REQUEST_TEMPLATE.md` to `.git/PR_DESCRIPTION.md`.
   - **Size guard** — embed only the LAST 200 lines of gate output (full log stays on disk for triage):
     ```bash
     tail -n 200 .agents/scratch/gate-output-{{TICKET_ID}}.txt >> .git/PR_DESCRIPTION.md
     ```
   - Populate all checklist items (`[x]`).
3. **Open Pull Request (Idempotent)** — intent: find an open PR whose head branch is `${BRANCH_NAME}`. NOTE: `tea pulls list` has NO `--head` flag; use `--fields index,head` and filter locally:
   ```bash
   resolve_pr_index() {
     tea pulls list --fields index,head --state open --output simple 2>/dev/null \
       | grep "${BRANCH_NAME}" | awk '{print $1}' | head -1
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
5. **Return to Base** (only now — the working tree is clean, so `checkout main` cannot strand or destroy doc edits):
   ```bash
   git checkout main && git pull origin main
   ```
6. Loop back to **Phase 1** to discover and execute the next unblocked SD-QA ticket.

---

## 🏁 Definition of Done for SD-QA Orchestration
- [ ] Ticket is verified unblocked before starting.
- [ ] User Grill session conducted and documented in `.agents/scratch/grill-<ticket>.md`.
- [ ] TDD Red-Green-Refactor cycle executed and committed.
- [ ] Fail-fast deterministic gatekeeper confirms 14/14 gates pass (`make gates`).
- [ ] Adversarial two-axis semantic review reports `PASS`.
- [ ] PR created idempotently via `tea` with machine evidence and team reviewers assigned.
- [ ] Documentation, ADRs, and `docs/sprints/ticket-tracker.md` atomically updated and synced (docs committed & pushed on the feature branch before `checkout main`).
- [ ] Ephemeral scratchpad files archived cleanly.
- [ ] Session termination guard honored: `.agents/scratch/session-state.md` tracks attempted tickets + the per-hop decision log, and already-attempted tickets are skipped in Phase 1.
- [ ] Cross-iteration defect convergence check performed: no recurring defect with the same `Location` + `Failure Type` across iterations.
- [ ] Workspace cleanup was scoped (`git clean -fdx .agents/scratch/` only, no workspace-wide clean) and defect history was moved to `.agents/defect-archive/` BEFORE any cleanup.
- [ ] PR publish errors handled: any `tea pulls create` / `tea pulls edit` failure wrote a structured defect payload and halted the ticket as blocked (never proceeded to Phase 8).
