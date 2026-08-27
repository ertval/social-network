# Taste Profile

## Workflow
- Drives code review / merge-readiness checks through repo-defined workflow recipes kept under `.agents/workflows/` (e.g., `audit.md`), invoked as `[audit](recipe;file:///…)`. When such a reference appears, read and follow the workflow file exactly — its phase ordering (deterministic gates first), early-exit rules, and output locations — rather than improvising an ad-hoc review. Confidence: 0.8
