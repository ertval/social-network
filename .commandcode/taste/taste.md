# Taste (Continuously Learned by [CommandCode][cmd])

[cmd]: https://commandcode.ai/

# makefile

- `make gates` should only run Go build and the gates binary (`go build ./...` + `go run cmd/gates/main.go --all`), not additional CI targets like `be-ci-new` or `fe-ci` which are already included in the gates. Confidence: 0.65

# reporting

- Prefers audit/review reports to be exactly and correctly grounded to verified code state with direct evidence, and roadmaps to comprehensively fix all drifts and errors rather than partial fixes. Confidence: 0.88
- Expects load-bearing claims to be re-verified directly against code (gates output, DB pragmas, routes, register validation, tracker lines) before rewriting reports to ensure precise grounding. Confidence: 0.82
- Prefers corrected/final audit reports to be created as a new versioned file (e.g., `sd-qa-audit-report-v2.md`) with findings grounded in verified conversation evidence, rather than overwriting the original report in place. Confidence: 0.85

- Wants audits/reports validated by spawning a few adversarial review agents that actively hunt for discrepancies (not confirm) against actual code/repo state, before trusting claims. Confidence: 0.8

# research

- When investigating a question, prefers thorough, multi-angle web searches (multiple query variations and follow-up searches) rather than a single search before answering. Confidence: 0.7

# workflow

- Once findings are verified and the deliverable is clearly specified, write the final artifact (e.g., the corrected report) immediately in the next turn instead of running more preparatory checks — the user pushes with repeated terse "finish the task" prompts when output stalls. Confidence: 0.65
- Leaves work uncommitted: does not run git commit/push unprompted, and instead finishes the file edits and offers to commit as a follow-up (per AGENTS.md conventions). Confidence: 0.6
