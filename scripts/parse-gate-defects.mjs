#!/usr/bin/env node
/**
 * parse-gate-defects.mjs
 * Translates `make gates` JSON/prose output into typed defect payload markdown.
 * Input: gate-output file (from `make gates > gate-output.txt`) or inline JSON.
 * Output: markdown defect payloads per failing gate, conforming to .agents/defect-schema.json
 *
 * Usage:
 *   node scripts/parse-gate-defects.mjs .agents/scratch/gate-output-S1-01.txt > .agents/scratch/defects-S1-01-iter1.md
 *   go run cmd/gates/main.go --all --json 2>&1 | node scripts/parse-gate-defects.mjs --stdin > defects.md
 */
import fs from "node:fs";

const FAILURE_TYPE_MAP = {
  boundaries: "StandardsViolation",
  "d5-boundaries": "StandardsViolation",
  dag: "StandardsViolation",
  "d6-dag": "StandardsViolation",
  layout: "StandardsViolation",
  "d1-layout": "StandardsViolation",
  branch: "StandardsViolation",
  tdd: "StandardsViolation",
  migrations: "StandardsViolation",
  security: "SecurityDefect",
  "scope-drift": "StandardsViolation",
  stack: "StandardsViolation",
  format: "StandardsViolation",
  lint: "StandardsViolation",
  "go-test": "StandardsViolation",
  coverage: "StandardsViolation",
  "coverage-delta": "StandardsViolation",
  frontend: "StandardsViolation",
};

const GATE_FILE_MAP = {
  "d5-boundaries": "gate_boundaries.go",
  "d6-dag": "gate_dag.go",
  "d1-layout": "gate_layout.go",
  "coverage-delta": "gate_coverage.go",
};

function extractJsonReport(text) {
  // Try to find a JSON object with { gates: [...] } or { report: ... }
  const candidates = [];
  // Greedy extraction: find all { ... } blocks, test parse
  let depth = 0, start = -1;
  for (let i = 0; i < text.length; i++) {
    if (text[i] === "{") {
      if (depth === 0) start = i;
      depth++;
    } else if (text[i] === "}") {
      depth--;
      if (depth === 0 && start !== -1) {
        const slice = text.slice(start, i + 1);
        try {
          const obj = JSON.parse(slice);
          candidates.push(obj);
        } catch {}
        start = -1;
      }
    }
  }
  for (const c of candidates) {
    if (c && Array.isArray(c.gates)) return c;
    if (c && c.report && Array.isArray(c.report.gates)) return c.report;
    if (c && Array.isArray(c.results)) return { gates: c.results };
  }
  return null;
}

function locationFromGate(gate) {
  // Try to extract file:line from message
  const m = gate.message?.match(/([\w/.-]+\.go:\d+(?:-\d+)?)/);
  if (m) return m[1];
  // fallback: gate file hint
  if (gate.file) return `${gate.file}:1`;
  const name = gate.gate || gate.name || "unknown";
  const fileName = GATE_FILE_MAP[name] || `gate_${name}.go`;
  return `internal/gates/${fileName}:1`;
}

function toDefectMarkdown(gate, iteration) {
  const name = gate.gate || gate.name || "unknown";
  const failureType = FAILURE_TYPE_MAP[name] || "GateViolation";
  const location = locationFromGate(gate);
  const observed = gate.message?.split("|")[0]?.trim().slice(0, 400) || `Gate ${name} failed`;
  const expected = gate.message?.includes("why:") ? gate.message.split("why:")[1]?.split("|")[0]?.trim().slice(0, 400) : `Gate ${name} must pass`;
  const reproduction = `make gates --gate=${name}  # or: go run cmd/gates/main.go --gate=${name}`;
  return `### DEFECT PAYLOAD (Iteration ${iteration}) — ${name}
- **Failure Type**: ${failureType}
- **Location**: \`${location}\`
- **Observed**: ${observed}
- **Expected**: ${expected}
- **Reproduction**: \`${reproduction}\`
- **Remediation**: Fix \`${name}\` gate — see \`${location}\` and re-run \`make gates --gate=${name}\`
- **Evidence**: \`${gate.message?.slice(0, 600) || "gate output"}\`
`;
}

function main() {
  const args = process.argv.slice(2);
  const iteration = Number(process.env.ITERATION) || Number(args.find(a => a.startsWith("--iter="))?.split("=")[1]) || 1;
  let text = "";
  if (args.includes("--stdin") || args.includes("-")) {
    text = fs.readFileSync(0, "utf8");
  } else {
    const file = args.find(a => !a.startsWith("--"));
    if (!file) {
      console.error("Usage: node scripts/parse-gate-defects.mjs <gate-output.txt> [--iter=N] | --stdin");
      process.exit(1);
    }
    text = fs.readFileSync(file, "utf8");
  }

  const report = extractJsonReport(text);
  if (report && report.gates) {
    const fails = report.gates.filter(g => g.status === "FAIL" || g.Status === "FAIL");
    if (fails.length === 0) {
      console.log("<!-- No failing gates — PASS -->");
      return;
    }
    for (const g of fails) console.log(toDefectMarkdown(g, iteration));
    return;
  }

  // Fallback: prose parsing — look for "FAIL" lines
  const failLines = text.split("\n").filter(l => /\bFAIL\b/.test(l));
  if (failLines.length === 0) {
    console.error("WARN: no JSON report and no FAIL lines found — gate output may be missing. Emitting generic defect.");
    console.log(`### DEFECT PAYLOAD (Iteration ${iteration})
- **Failure Type**: GateViolation
- **Location**: \`internal/gates/runner.go:1\`
- **Observed**: Gate output had no parsable PASS/FAIL — see raw log
- **Expected**: Deterministic gates must emit JSON with Overall PASS and per-gate status
- **Reproduction**: \`make gates --all 2>&1 | tee gate-output.txt\`
- **Remediation**: Fix gate execution (missing tool or crash) so \`make gates\` produces JSON
`);
    return;
  }
  for (const line of failLines) {
    console.log(`### DEFECT PAYLOAD (Iteration ${iteration})
- **Failure Type**: GateViolation
- **Location**: \`${line.match(/([\w/.-]+\.go:\d+)/)?.[1] || "internal/gates/runner.go:1"}\`
- **Observed**: ${line.slice(0, 400)}
- **Expected**: Gate must report PASS
- **Reproduction**: \`make gates 2>&1 | grep FAIL\`
- **Remediation**: Fix the failing gate per its message
`);
  }
}

main();
