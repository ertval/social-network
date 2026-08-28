#!/usr/bin/env bats

setup() {
  resolve_pr_index() {
    # exact copy from orchestrator Phase 7 (awk exact)
    local BRANCH_NAME="$1"
    local LIST="$2"
    echo "$LIST" | awk -v b="$BRANCH_NAME" '$2==b {print $1; exit}'
  }
  resolve_pr_index_old() {
    local BRANCH_NAME="$1"
    local LIST="$2"
    echo "$LIST" | grep "$BRANCH_NAME" | awk '{print $1}' | head -1
  }
}

@test "exact match does not collide S1-BE-1 vs S1-BE-10" {
  LIST="103 ekaramet/S6-SD-35-gates-strict-audit-remediation
104 ekaramet/S6-SD-35-gates-strict
105 ekaramet/S6-SD-3-gates"
  BRANCH="ekaramet/S6-SD-35-gates-strict"
  run resolve_pr_index "$BRANCH" "$LIST"
  [ "$output" = "104" ]
  # old grep would match 103 as well (prefix)
  run resolve_pr_index_old "$BRANCH" "$LIST"
  # grep first match is 103 (wrong)
  [ "$output" = "103" ]
}

@test "exact match finds correct PR when multiple" {
  LIST="103 ekaramet/S1-BE-1-foo
104 ekaramet/S1-BE-10-foo"
  run resolve_pr_index "ekaramet/S1-BE-10-foo" "$LIST"
  [ "$output" = "104" ]
  run resolve_pr_index "ekaramet/S1-BE-1-foo" "$LIST"
  [ "$output" = "103" ]
}

@test "exact match returns empty when not found" {
  LIST="103 ekaramet/S1-BE-1-foo"
  run resolve_pr_index "ekaramet/S2-BE-99-bar" "$LIST"
  [ -z "$output" ]
}

@test "re-lookup after create recovers PR when stdout unparseable" {
  LIST="42 ekaramet/S9-SD-99-foo"
  # Simulate CREATE_OUT without number -> fallback re-lookup
  CREATE_OUT="Created pull request"
  PR_NUM=$(printf '%s' "$CREATE_OUT" | grep -oE '#?[0-9]+' | tr -d '#' | head -1)
  [ -z "$PR_NUM" ]
  run resolve_pr_index "ekaramet/S9-SD-99-foo" "$LIST"
  [ "$output" = "42" ]
}
