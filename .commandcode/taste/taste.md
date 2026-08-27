# Taste Profile

## Workflow
- Drives code review / merge-readiness checks through repo-defined workflow recipes kept under `.agents/workflows/` (e.g., `audit.md`), invoked as `[audit](recipe;file:///…)`. When such a reference appears, read and follow the workflow file exactly — its phase ordering (deterministic gates first), early-exit rules, and output locations — rather than improvising an ad-hoc review. Confidence: 0.8
- Asks "what is X / who made X" questions about repo artifacts and wants answers grounded in git-history forensics (`git log --all --follow -- <path>`, `git show <commit>[:<path>]`) that name the exact commits, authors, and contents — not generic textbook explanations. Confidence: 0.55

## Tooling
- Repos are migrating off GitHub to self-hosted Gitea: deletion of GitHub-specific config (`.github/workflows/*`, `dependabot.yml`) is intentional — don't flag it as a regression or recommend GitHub-only tooling (Dependabot); dependency freshness is verified manually via `make gates`. Confidence: 0.55
